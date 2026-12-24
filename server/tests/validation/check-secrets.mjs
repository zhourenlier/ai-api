import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = process.cwd().endsWith('server') ? '..' : '.';
const ignored = new Set(['.git', '.codegraph', 'node_modules', 'dist', 'coverage', 'ent']);
const ignoredPaths = new Set(['server/deploy/keys']);
const extensions = new Set([
  '.go',
  '.js',
  '.mjs',
  '.ts',
  '.vue',
  '.yaml',
  '.yml',
  '.json',
  '.toml',
  '.properties',
  '.conf',
  '.env',
  '.pem',
  '.key',
  '.md',
  '.sh',
]);
const patterns = [
  /webhook\/send\?key=[A-Za-z0-9-]{20,}/,
  /-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----/,
  /\bAKIA[0-9A-Z]{16}\b/,
  /\bgh[ps]_[A-Za-z0-9]{30,}\b/,
  /\bAIza[0-9A-Za-z_-]{30,}\b/,
];
const violations = [];

function walk(directory) {
  for (const entry of readdirSync(directory)) {
    if (ignored.has(entry)) continue;
    const path = join(directory, entry);
    const rel = relative(root, path).replace(/\\/g, '/');
    if (ignoredPaths.has(rel)) continue;
    if (statSync(path).isDirectory()) {
      walk(path);
      continue;
    }
    const extension = entry.slice(entry.lastIndexOf('.'));
    if (!extensions.has(extension)) continue;
    const content = readFileSync(path, 'utf8');
    if (patterns.some((pattern) => pattern.test(content))) violations.push(relative(root, path));
  }
}

for (const directory of ['server', 'frontend', 'deploy', 'docs']) walk(join(root, directory));
if (violations.length) {
  console.error(`检测到疑似硬编码密钥:\n${violations.join('\n')}`);
  process.exit(1);
}
console.log('高置信密钥扫描通过。');
