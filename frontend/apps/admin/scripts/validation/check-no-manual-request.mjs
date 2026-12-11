import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const violations = [];

function visit(directory) {
  for (const entry of readdirSync(directory)) {
    const path = join(directory, entry);
    if (statSync(path).isDirectory()) visit(path);
    else if (/\.(ts|vue)$/.test(entry)) {
      const content = readFileSync(path, 'utf8');
      if (/\b(fetch|axios)\s*\(/.test(content)) violations.push(path);
    }
  }
}

if (existsSync('src')) visit('src');
if (violations.length) {
  console.error(
    `Admin 应用禁止手写 HTTP 请求，请使用 @project/api-client:\n${violations.join('\n')}`,
  );
  process.exit(1);
}

console.log('Admin 应用 API 调用约束校验通过。');
