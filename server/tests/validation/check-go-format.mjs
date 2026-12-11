import { readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { execFileSync } from 'node:child_process';

const root = process.cwd();
const files = [];
function walk(directory) {
  for (const entry of readdirSync(directory)) {
    if (entry === 'ent') continue;
    const path = join(directory, entry);
    if (statSync(path).isDirectory()) walk(path);
    else if (entry.endsWith('.go')) files.push(path);
  }
}
walk(root);
const unformatted = files.filter((file) => execFileSync('gofmt', ['-d', file], { encoding: 'utf8' }).length > 0);
if (unformatted.length) {
  console.error(`Go 文件未格式化:\n${unformatted.join('\n')}`);
  process.exit(1);
}
console.log('Go 格式校验通过。');
