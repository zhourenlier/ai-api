import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const sdkSrcDir = join(process.cwd(), 'packages', 'api-client', 'src');
const violations = [];

function walk(dir) {
  const files = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      files.push(...walk(full));
    } else if (full.endsWith('.ts')) {
      files.push(full);
    }
  }
  return files;
}

for (const file of walk(sdkSrcDir)) {
  const rel = relative(sdkSrcDir, file).replace(/\\/g, '/');
  if (rel === 'generated.ts') continue;
  const content = readFileSync(file, 'utf8');
  if (/from\s+['"](vue|pinia|vue-router|element-plus)['"]/.test(content)) {
    violations.push(`Admin SDK 不得依赖前端 UI/框架: packages/api-client/src/${rel}`);
  }
}

if (violations.length > 0) {
  console.error('Admin SDK 零框架依赖门禁未通过:\n' + violations.join('\n'));
  process.exit(1);
}
console.log('Admin SDK 零框架依赖门禁校验通过。');
