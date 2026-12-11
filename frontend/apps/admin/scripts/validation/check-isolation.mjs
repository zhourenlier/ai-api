import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const appRoot = resolve(scriptDirectory, '../..');
const manifest = JSON.parse(readFileSync(resolve(appRoot, 'package.json'), 'utf8'));
const dependencies = { ...manifest.dependencies, ...manifest.devDependencies };
const violations = [];

function isWithin(root, candidate) {
  const path = relative(root, candidate);
  return path === '' || (!path.startsWith('..') && !path.includes(':'));
}

function inspectImports(file) {
  const content = readFileSync(file, 'utf8');
  const pattern = /(?:from\s*|import\s*(?:\(\s*)?|require\s*\(\s*)(['"])([^'"]+)\1/g;
  for (const match of content.matchAll(pattern)) {
    const specifier = match[2];
    if (specifier.startsWith('.')) {
      if (!isWithin(appRoot, resolve(dirname(file), specifier))) {
        violations.push(`${file}: 相对导入越出 Admin 应用边界 (${specifier})`);
      }
      continue;
    }
    if (
      specifier.startsWith('/') ||
      specifier.includes('apps/web') ||
      specifier.includes('frontend/packages') ||
      specifier === '@project/web' ||
      specifier.startsWith('@project/web/')
    ) {
      violations.push(`${file}: 非法跨应用或根共享导入 (${specifier})`);
    }
  }
}

function visit(directory) {
  for (const entry of readdirSync(directory)) {
    if (['coverage', 'dist', 'node_modules'].includes(entry)) continue;
    const path = resolve(directory, entry);
    if (statSync(path).isDirectory()) visit(path);
    else if (/\.(mjs|cjs|js|jsx|ts|tsx|mts|cts|vue)$/.test(entry)) inspectImports(path);
  }
}

if (dependencies['@project/api-client'] !== 'file:packages/api-client') {
  violations.push('Admin 必须通过 file:packages/api-client 解析私有 @project/api-client。');
}
for (const [name, version] of Object.entries(dependencies)) {
  if (typeof version !== 'string') continue;
  if (version.startsWith('workspace:') || version.includes('../') || name === '@project/web') {
    violations.push(`Admin 依赖不允许共享或跨应用解析: ${name}@${version}`);
  }
}
if (manifest.workspaces) violations.push('Admin 不得声明共享 workspace。');
for (const config of ['vite.config.ts', 'vitest.config.ts', 'eslint.config.js']) {
  const file = resolve(appRoot, config);
  if (existsSync(file)) inspectImports(file);
}
for (const directory of ['src', 'packages', 'scripts', 'tests']) {
  const path = resolve(appRoot, directory);
  if (existsSync(path)) visit(path);
}

if (violations.length) {
  console.error(`Admin 应用隔离校验失败:\n${violations.join('\n')}`);
  process.exit(1);
}

console.log('Admin 应用隔离校验通过。');
