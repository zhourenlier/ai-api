import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const appRoot = process.cwd();
const sdkSrcDir = join(appRoot, 'packages', 'api-client', 'src');
const appSrcDir = join(appRoot, 'src');
const violations = [];

function walk(dir) {
  const files = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      files.push(...walk(full));
    } else if (full.endsWith('.ts') || full.endsWith('.vue')) {
      files.push(full);
    }
  }
  return files;
}

for (const file of walk(sdkSrcDir)) {
  const rel = relative(sdkSrcDir, file).replace(/\\/g, '/');
  if (rel === 'generated.ts') continue;
  const content = readFileSync(file, 'utf8');
  const codeOnly = content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '');
  if (/from\s+['"](vue|pinia|vue-router)['"]/.test(codeOnly)) {
    violations.push(`SDK 不得依赖前端框架: packages/api-client/src/${rel}`);
  }
  if (
    rel !== 'platform/browser.ts' &&
    /\b(window|localStorage|sessionStorage|document|navigator|DOMException|Headers|Response)\b/.test(
      codeOnly,
    )
  ) {
    violations.push(
      `浏览器/DOM 全局符号仅允许出现在 platform/browser.ts: packages/api-client/src/${rel}`,
    );
  }
  if (rel !== 'platform/browser.ts' && rel !== 'platform/memory.ts' && /\bfetch\b/.test(codeOnly)) {
    violations.push(
      `核心层不得直接依赖 fetch（应通过 PlatformAdapter.http 调用）: packages/api-client/src/${rel}`,
    );
  }
}

for (const file of walk(appSrcDir)) {
  const rel = relative(appSrcDir, file).replace(/\\/g, '/');
  const content = readFileSync(file, 'utf8');
  if (
    /project_web_token|project_web_session|project_web_device_code|project_sdk_session/.test(
      content,
    )
  ) {
    violations.push(`应用层严禁直接读写 SDK Token/设备码存储键: src/${rel}`);
  }
}

if (violations.length > 0) {
  console.error('Web SDK 移植边界门禁未通过:\n' + violations.join('\n'));
  process.exit(1);
}
console.log('Web SDK 移植边界与零框架依赖门禁校验通过。');
