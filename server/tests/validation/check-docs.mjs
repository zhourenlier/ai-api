import { existsSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = process.cwd();
const scanRoots = ['docs', 'frontend', 'server'];
const ignored = new Set(['node_modules', 'dist', 'coverage', '.git', '.idea', '.vscode']);
const exemptSubtreePrefixes = [
  '.github',
  '.githooks',
  'scripts',
  'templates',
  'third_party',
  'server/migrations',
  'server/deploy',
  'server/tests',
];
const exemptSubtreePatterns = [/^server\/services\/[^/]+\/tests(?:\/|$)/];
const exemptDirNames = new Set([
  'tests',
  'assets',
  'styles',
  'icons',
  'types',
  'enums',
  'generated',
  'public',
  '__snapshots__',
]);
const missing = [];

// isExemptDirectory 判断目录是否属于工具/部署/迁移/测试子树或自解释资源目录，豁免强制 README.md 校验。
function isExemptDirectory(relPath) {
  const normalized = relPath.replaceAll('\\', '/');
  for (const prefix of exemptSubtreePrefixes) {
    if (normalized === prefix || normalized.startsWith(`${prefix}/`)) return true;
  }
  if (exemptSubtreePatterns.some((pattern) => pattern.test(normalized))) return true;
  return normalized.split('/').some((segment) => exemptDirNames.has(segment));
}

function visit(directory) {
  const name = (relative(root, directory) || '.').replaceAll('\\', '/');
  if (isExemptDirectory(name)) return;
  const entries = readdirSync(directory);
  // Empty directories are not version-controlled and can remain locally after a file-only deletion.
  if (entries.length && !existsSync(join(directory, 'README.md'))) missing.push(name);
  for (const entry of entries) {
    if (ignored.has(entry)) continue;
    const child = join(directory, entry);
    const childRelative = relative(root, child).replaceAll('\\', '/');
    const isDefaultEntSchema = childRelative === 'server/data/default/ent/schema' || childRelative.startsWith('server/data/default/ent/schema/');
    const isProductEntSchema = childRelative === 'server/data/product/ent/schema' || childRelative.startsWith('server/data/product/ent/schema/');
    if (childRelative.startsWith('server/data/default/ent/') && !isDefaultEntSchema) continue;
    if (childRelative.startsWith('server/data/product/ent/') && !isProductEntSchema) continue;
    if (statSync(child).isDirectory()) visit(child);
  }
}

for (const item of scanRoots) {
  const directory = join(root, item);
  if (!existsSync(directory)) missing.push(item);
  else visit(directory);
}

if (missing.length) {
  console.error(`缺少 README.md 的目录:\n${missing.map((item) => `- ${item}`).join('\n')}`);
  process.exit(1);
}
console.log('目录 README 校验通过。');
