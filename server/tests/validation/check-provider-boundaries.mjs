import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const root = existsSync('server/go.mod') ? '.' : '..';
const server = join(root, 'server');
const queryViolations = [];
const testViolations = [];
const missingProviders = [];
const architectureViolations = [];

function walk(directory) {
  for (const entry of readdirSync(directory)) {
    const file = join(directory, entry);
    const source = relative(root, file).replaceAll('\\', '/');
    if (statSync(file).isDirectory()) {
      if (source.includes('/ent')) continue;
      walk(file);
      continue;
    }
    if (!entry.endsWith('.go')) continue;
    const isAllowedTestLocation =
      source.startsWith('server/tests/') ||
      /^server\/services\/(?:admin|api|common|worker)\/tests\//.test(source);
    if (entry.endsWith('_test.go') && !isAllowedTestLocation) testViolations.push(source);
    if (!source.startsWith('server/data/default/') && !source.startsWith('server/data/product/') && /(?:\.client|\.db)\..*\.(?:Query|Create|Update|Delete|Tx)\(/.test(readFileSync(file, 'utf8'))) queryViolations.push(source);
  }
}

function checkInternal(directory) {
  for (const entry of readdirSync(directory)) {
    const file = join(directory, entry);
    if (!statSync(file).isDirectory()) continue;
    if (entry === 'internal') { checkInternal(file); continue; }
    const goFiles = readdirSync(file).filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'));
    const path = relative(root, file).replaceAll('\\', '/');
    if (path.includes('/internal/') && !path.startsWith('server/services/worker/internal/') && goFiles.length && !goFiles.some((name) => readFileSync(join(file, name), 'utf8').includes('ProviderSet'))) missingProviders.push(path);
    checkInternal(file);
  }
}

walk(server);
checkInternal(join(server, 'services'));
for (const service of ['api', 'admin', 'common']) {
  const serviceRoot = join(server, 'services', service);
  for (const forbidden of ['internal/handler', 'internal/service']) {
    const removed = join(serviceRoot, forbidden);
    if (existsSync(removed) && readdirSync(removed).length) architectureViolations.push(`${service}/${forbidden} 已移除，禁止恢复`);
  }
  const router = join(serviceRoot, 'api', 'router.go');
  if (!existsSync(router)) architectureViolations.push(`${service}/api/router.go 缺失`);
  else if (/services\/(?:api|admin|common)\/internal\/(?:biz|repository)|data\/default\/ent/.test(readFileSync(router, 'utf8'))) architectureViolations.push(`${service}/api/router.go 不得依赖业务或数据层`);
}
const httpmw = join(server, 'pkg', 'httpmw');
if (!existsSync(join(httpmw, 'provider.go')) || !existsSync(join(httpmw, 'health.go')) || !existsSync(join(httpmw, 'middleware.go'))) architectureViolations.push('pkg/httpmw 必须提供 health、middleware 与 ProviderSet');
for (const entry of readdirSync(httpmw)) {
  if (!entry.endsWith('.go')) continue;
  const source = readFileSync(join(httpmw, entry), 'utf8');
  if (/project\.com\/services\/(?:api|admin|common|worker)|project\.com\/data\/(?:default|product)(?:\/ent)?/.test(source)) architectureViolations.push(`pkg/httpmw/${entry} 不得依赖服务业务或数据层`);
}
if (queryViolations.length || testViolations.length || missingProviders.length || architectureViolations.length) {
  if (queryViolations.length) console.error(`仅 data/default 与 data/product 可构造 Ent 查询或事务:\n${queryViolations.join('\n')}`);
  if (testViolations.length) console.error(`业务源码目录禁止散落测试文件，请统一放入 server/tests/ 或 server/services/<service>/tests/ 集中目录:\n${testViolations.join('\n')}`);
  if (missingProviders.length) console.error(`非空 internal 目录缺少 ProviderSet:\n${missingProviders.join('\n')}`);
  if (architectureViolations.length) console.error(`服务架构边界不符合:\n${architectureViolations.join('\n')}`);
  process.exit(1);
}
console.log('Provider 边界与集中测试结构校验通过。');
