import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { basename, join, relative } from 'node:path';

const LIMITS = {
  vueTotalLines: 1000,
  vueScriptLines: 350,
  vueStyleLines: 250,
  tsFileLines: 800,
  tsFuncLines: 120,
  tsFactoryFuncLines: 300,
  tsFuncParams: 5,
  tsControlNest: 4,
};

const FORBIDDEN_FILES = new Set(['utils.ts', 'helpers.ts', 'misc.ts']);
const SKIP_DIRS = new Set(['generated', 'node_modules', 'dist', 'tests', '.git']);

const root = existsSync('server/go.mod') ? '.' : '..';
const scanRoots = [
  join(root, 'frontend/apps/admin/src'),
  join(root, 'frontend/apps/admin/packages/api-client/src'),
  join(root, 'frontend/apps/web/src'),
  join(root, 'frontend/apps/web/packages/api-client/src'),
];

const violations = [];

function walk(dir) {
  if (!existsSync(dir)) return;
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      if (SKIP_DIRS.has(entry)) continue;
      walk(full);
      continue;
    }
    if (entry === 'generated.ts' || entry.endsWith('.d.ts') || entry.endsWith('.spec.ts') || entry.endsWith('.test.ts')) continue;
    if (!entry.endsWith('.vue') && !entry.endsWith('.ts')) continue;
    inspectFile(full);
  }
}

function inspectFile(fullPath) {
  const rel = relative(root, fullPath).replaceAll('\\', '/');
  const name = basename(fullPath).toLowerCase();
  if (FORBIDDEN_FILES.has(name)) {
    violations.push(`${rel}: 禁止使用万能杂物桶文件名 ${basename(fullPath)}，请按职责命名`);
  }

  const content = readFileSync(fullPath, 'utf8');
  const totalLines = countLines(content);

  if (fullPath.endsWith('.vue')) {
    if (totalLines > LIMITS.vueTotalLines) {
      violations.push(`${rel}: Vue 文件总行数 ${totalLines} 超过上限 ${LIMITS.vueTotalLines}`);
    }
    const scriptBody = extractSection(content, 'script');
    if (scriptBody !== null) {
      const scriptLines = countLines(scriptBody);
      if (scriptLines > LIMITS.vueScriptLines) {
        violations.push(`${rel}: <script> 行数 ${scriptLines} 超过上限 ${LIMITS.vueScriptLines}（请抽离同目录 useXxxPage.ts）`);
      }
      inspectFunctions(rel, scriptBody);
    }
    const styleBody = extractSection(content, 'style');
    if (styleBody !== null) {
      const styleLines = countLines(styleBody);
      if (styleLines > LIMITS.vueStyleLines) {
        violations.push(`${rel}: <style> 行数 ${styleLines} 超过上限 ${LIMITS.vueStyleLines}（请抽离独立 .css 文件）`);
      }
    }
    return;
  }

  if (!isApiClientTypesFile(rel) && totalLines > LIMITS.tsFileLines) {
    violations.push(`${rel}: TS 文件行数 ${totalLines} 超过上限 ${LIMITS.tsFileLines}`);
  }
  inspectFunctions(rel, content);
}

// isApiClientTypesFile 判断路径是否为前端 SDK 纯类型汇总文件，豁免单文件 800 行上限。
function isApiClientTypesFile(rel) {
  return /(?:^|\/)packages\/api-client\/src\/types(?:\/[^/]+)?\.ts$/.test(rel);
}

function countLines(text) {
  const trimmed = text.replace(/^\r?\n|\r?\n$/g, '');
  if (!trimmed) return 0;
  return trimmed.split(/\r?\n/).length;
}

function extractSection(vueContent, tag) {
  const match = vueContent.match(new RegExp(`<${tag}[^>]*>([\\s\\S]*?)</${tag}>`));
  return match ? match[1] : null;
}

// stripCommentsAndStrings 保留换行符以维持精确行号，同时移除注释与字符串字面量防止大括号/逗号误判。
function stripCommentsAndStrings(code) {
  let out = '';
  let i = 0;
  while (i < code.length) {
    const ch = code[i];
    const next = code[i + 1];
    if (ch === '/' && next === '/') {
      while (i < code.length && code[i] !== '\n') i++;
      continue;
    }
    if (ch === '/' && next === '*') {
      i += 2;
      while (i < code.length && !(code[i] === '*' && code[i + 1] === '/')) {
        if (code[i] === '\n') out += '\n';
        i++;
      }
      i += 2;
      continue;
    }
    if (ch === '\'' || ch === '"' || ch === '`') {
      const quote = ch;
      out += ' ';
      i++;
      while (i < code.length && code[i] !== quote) {
        if (code[i] === '\\') {
          i += 2;
          continue;
        }
        if (code[i] === '\n') out += '\n';
        i++;
      }
      i++;
      continue;
    }
    out += ch;
    i++;
  }
  return out;
}

function inspectFunctions(rel, rawCode) {
  const clean = stripCommentsAndStrings(rawCode);
  const lines = clean.split(/\r?\n/);

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const fnMatch =
      line.match(/^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s+(\w+)\s*(?:<[^>]*>)?\s*\(([^)]*)\)/) ||
      line.match(/^\s*(?:export\s+)?const\s+(\w+)\s*=\s*(?:async\s+)?\(([^)]*)\)\s*(?::[^{=]+)?=>\s*\{/);
    if (!fnMatch) continue;

    const fnName = fnMatch[1];
    const paramText = fnMatch[2];
    const paramCount = countTopLevelParams(paramText);
    if (paramCount > LIMITS.tsFuncParams) {
      violations.push(`${rel}:${i + 1} ${fnName}: 参数个数 ${paramCount} 超过上限 ${LIMITS.tsFuncParams}（请合并为具名 options 对象）`);
    }

    const endIdx = findMatchingBraceLine(lines, i);
    if (endIdx < i) continue;

    const fnLines = endIdx - i + 1;
    const isFactory = /^(?:use|create)[A-Z]/.test(fnName);
    const maxLines = isFactory ? LIMITS.tsFactoryFuncLines : LIMITS.tsFuncLines;
    if (fnLines > maxLines) {
      violations.push(`${rel}:${i + 1} ${fnName}: 函数行数 ${fnLines} 超过上限 ${maxLines}`);
    }

    const nest = measureControlNesting(lines.slice(i, endIdx + 1));
    if (nest > LIMITS.tsControlNest) {
      violations.push(`${rel}:${i + 1} ${fnName}: 控制流嵌套深度 ${nest} 超过上限 ${LIMITS.tsControlNest}（请用卫语句或子函数展平）`);
    }
  }
}

function countTopLevelParams(paramText) {
  const trimmed = paramText.trim();
  if (!trimmed) return 0;
  let count = 1;
  let round = 0;
  let curly = 0;
  let square = 0;
  let angle = 0;
  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i];
    if (ch === '(') round++;
    else if (ch === ')') round--;
    else if (ch === '{') curly++;
    else if (ch === '}') curly--;
    else if (ch === '[') square++;
    else if (ch === ']') square--;
    else if (ch === '<') angle++;
    else if (ch === '>') angle = Math.max(0, angle - 1);
    else if (ch === ',' && round === 0 && curly === 0 && square === 0 && angle === 0) {
      if (trimmed.slice(i + 1).trim().length > 0) count++;
    }
  }
  return count;
}

function findMatchingBraceLine(lines, startLine) {
  let depth = 0;
  let started = false;
  for (let j = startLine; j < lines.length; j++) {
    for (const ch of lines[j]) {
      if (ch === '{') {
        depth++;
        started = true;
      } else if (ch === '}') {
        depth--;
      }
    }
    if (started && depth === 0) return j;
  }
  return -1;
}

// measureControlNesting 仅统计 if/for/while/switch/try 控制流嵌套深度，忽略对象字面量与普通回调块。
function measureControlNesting(fnLines) {
  const stack = [];
  let maxDepth = 0;
  const controlRe = /\b(?:if|for|while|switch|try)\b/;
  const elseIfRe = /\belse\s+if\b/;

  for (let idx = 1; idx < fnLines.length; idx++) {
    const line = fnLines[idx];
    const isControl = controlRe.test(line) && !elseIfRe.test(line);
    let assignedControl = false;
    for (const ch of line) {
      if (ch === '{') {
        const mark = isControl && !assignedControl;
        if (mark) assignedControl = true;
        stack.push(mark);
        const depth = stack.filter(Boolean).length;
        if (depth > maxDepth) maxDepth = depth;
      } else if (ch === '}') {
        stack.pop();
      }
    }
  }
  return maxDepth;
}

for (const dir of scanRoots) {
  walk(dir);
}

if (violations.length) {
  console.error(`前端代码规模与复杂度门禁未通过:\n${violations.join('\n')}`);
  process.exit(1);
}
console.log('前端代码规模与复杂度门禁校验通过。');
