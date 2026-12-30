import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = existsSync('server/go.mod') ? '.' : '..';
const adminSrcRoot = join(root, 'frontend/apps/admin/src');
const adminModulesRoot = join(adminSrcRoot, 'modules');
const SKIP_DIRS = new Set(['node_modules', 'dist', 'tests', '.git', 'generated']);

const violations = [];

function walkFiles(dir, collector = []) {
  if (!existsSync(dir)) return collector;
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      if (SKIP_DIRS.has(entry)) continue;
      walkFiles(full, collector);
      continue;
    }
    if (entry.endsWith('.d.ts') || entry.endsWith('.spec.ts') || entry.endsWith('.test.ts')) continue;
    if (entry.endsWith('.vue') || entry.endsWith('.ts')) collector.push(full);
  }
  return collector;
}

/**
 * 在跳过字符串字面量与单/多行注释的前提下，查找从 openBraceIndex ('{') 开始配对闭合的 '}' 下标。
 */
function findMatchingBrace(source, openBraceIndex) {
  let depth = 0;
  let i = openBraceIndex;
  while (i < source.length) {
    const ch = source[i];
    const next = source[i + 1];
    if (ch === '/' && next === '/') {
      const nl = source.indexOf('\n', i + 2);
      i = nl === -1 ? source.length : nl + 1;
      continue;
    }
    if (ch === '/' && next === '*') {
      const end = source.indexOf('*/', i + 2);
      i = end === -1 ? source.length : end + 2;
      continue;
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      const quote = ch;
      i += 1;
      while (i < source.length) {
        if (source[i] === '\\') {
          i += 2;
          continue;
        }
        if (source[i] === quote) {
          i += 1;
          break;
        }
        i += 1;
      }
      continue;
    }
    if (ch === '{') depth += 1;
    else if (ch === '}') {
      depth -= 1;
      if (depth === 0) return i;
    }
    i += 1;
  }
  return -1;
}

/**
 * 解析源码中全部 `try { ... } catch (errVar) { ... }` 结构的精确区间与完整 catch 块体（支持任意嵌套花括号）。
 */
function collectTryCatchBlocks(source) {
  const blocks = [];
  const tryRegex = /\btry\s*\{/g;
  let match;
  while ((match = tryRegex.exec(source)) !== null) {
    const tryOpen = source.indexOf('{', match.index);
    const tryClose = findMatchingBrace(source, tryOpen);
    if (tryClose === -1) continue;

    const afterTry = source.slice(tryClose + 1);
    const catchHead = afterTry.match(/^\s*catch\s*(?:\(\s*([A-Za-z_$][\w$]*)\s*(?::[^)]*)?\))?\s*\{/);
    if (!catchHead) continue;

    const catchOpen = tryClose + 1 + catchHead[0].lastIndexOf('{');
    const catchClose = findMatchingBrace(source, catchOpen);
    if (catchClose === -1) continue;

    blocks.push({
      tryStart: tryOpen,
      tryEnd: tryClose,
      errVar: catchHead[1] || '',
      catchBody: source.slice(catchOpen + 1, catchClose),
    });
  }
  return blocks;
}

/**
 * 检查 Element Plus ElMessageBox.confirm / prompt 的取消与右上角关闭静默处理：
 * - 优先使用 src/shared/useConfirmMutation.ts 的 runWithConfirm / runWithPrompt；
 * - 若业务文件直接调用 ElMessageBox.confirm / prompt，必须位于 try { ... } catch { ... } 内，
 *   且配对的完整 catch 块必须同时静默忽略 'cancel' 与 'close'（如 isMessageBoxCancel、判断 'cancel' && 'close' 或直接 return）。
 */
function inspectMessageBoxCancelHandling(fullPath) {
  const rel = relative(root, fullPath).replaceAll('\\', '/');
  if (rel.endsWith('src/shared/useConfirmMutation.ts')) return;

  const content = readFileSync(fullPath, 'utf8');
  if (!content.includes('ElMessageBox')) return;

  const tryBlocks = collectTryCatchBlocks(content);
  const regex = /ElMessageBox\.(confirm|prompt)\s*\(/g;
  let match;
  while ((match = regex.exec(content)) !== null) {
    const pos = match.index;
    const line = content.slice(0, pos).split(/\r?\n/).length;
    const enclosing = tryBlocks
      .filter((b) => pos > b.tryStart && pos < b.tryEnd)
      .sort((a, b) => b.tryStart - a.tryStart)[0];

    if (!enclosing) {
      violations.push(
        `${rel}:${line}: 调用 ElMessageBox.${match[1]} 必须包裹在 try/catch 中并静默处理取消/关闭（推荐使用 runWithConfirm / runWithPrompt）`,
      );
      continue;
    }

    const { errVar, catchBody } = enclosing;
    const isBareReturn = !errVar && /^\s*return\b[^;]*;?\s*$/.test(catchBody);
    const usesHelper = /isMessageBoxCancel\s*\(/.test(catchBody);
    const checksBoth =
      (catchBody.includes("'cancel'") || catchBody.includes('"cancel"')) &&
      (catchBody.includes("'close'") || catchBody.includes('"close"'));
    if (!isBareReturn && !usesHelper && !checksBoth) {
      violations.push(
        `${rel}:${line}: ElMessageBox.${match[1]} 配对的 catch 块必须同时静默忽略 'cancel' 与 'close'（建议使用 isMessageBoxCancel 或 runWithConfirm）`,
      );
    }
  }
}

/**
 * 检查 Admin 产品作用域模块（使用了 ProductContextBanner 或读取 productStore.currentProductKey 的模块目录）：
 * 必须在该模块内通过 watch(...currentProductKey...) 监听顶部当前产品切换并自动刷新数据。
 */
function inspectProductScopedModuleWatch() {
  if (!existsSync(adminModulesRoot)) return;
  for (const modName of readdirSync(adminModulesRoot)) {
    if (modName === 'product') continue;
    const modDir = join(adminModulesRoot, modName);
    if (!statSync(modDir).isDirectory()) continue;

    const files = walkFiles(modDir);
    let usesProductScope = false;
    let watchesProductKey = false;

    for (const file of files) {
      const content = readFileSync(file, 'utf8');
      if (content.includes('ProductContextBanner') || content.includes('productStore.currentProductKey')) {
        usesProductScope = true;
      }
      if (/watch\s*\([\s\S]{0,200}?currentProductKey/.test(content)) {
        watchesProductKey = true;
      }
    }

    if (usesProductScope && !watchesProductKey) {
      const relDir = relative(root, modDir).replaceAll('\\', '/');
      violations.push(
        `${relDir}: 产品作用域模块使用了 ProductContextBanner 或 currentProductKey，但未通过 watch(...currentProductKey...) 监听产品切换自动刷新`,
      );
    }
  }
}

for (const file of walkFiles(adminSrcRoot)) {
  inspectMessageBoxCancelHandling(file);
}
inspectProductScopedModuleWatch();

if (violations.length > 0) {
  console.error(`前端交互与产品作用域约定门禁未通过（共 ${violations.length} 项）：`);
  for (const v of violations) {
    console.error(`  - ${v}`);
  }
  process.exit(1);
}

console.log('前端交互与产品作用域约定门禁校验通过。');
