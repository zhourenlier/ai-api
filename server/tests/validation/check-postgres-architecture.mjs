import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const root = existsSync('server/go.mod') ? '.' : '..';
const forbiddenFiles = [
  'deploy/docker-compose.dev.yml',
  'server/deploy/Dockerfile',
  'server/data/default/outbox_repository.go',
  'server/services/worker/internal/worker/dispatcher.go',
];
const present = forbiddenFiles.filter((file) => existsSync(join(root, file)));
if (present.length) {
  console.error(`不允许保留的基础设施或 Outbox 文件: ${present.join(', ')}`);
  process.exit(1);
}

const module = readFileSync(join(root, 'server/go.mod'), 'utf8');
if (!module.includes('github.com/jackc/pgx/v5') || module.includes('github.com/go-sql-driver/mysql')) {
  console.error('server/go.mod 必须只使用 PostgreSQL (pgx/v5) 驱动，且不得包含 go-sql-driver/mysql。');
  process.exit(1);
}
const configuration = readFileSync(join(root, 'server/deploy/configs/config.example.yaml'), 'utf8');
if (!/source:\s*postgres(?:ql)?:\/\//.test(configuration)) {
  console.error('配置样例必须包含 PostgreSQL URL DSN（postgres://...）。');
  process.exit(1);
}

const sourceFiles = [];
function walk(directory) {
  for (const entry of readdirSync(directory)) {
    const file = join(directory, entry);
    if (statSync(file).isDirectory()) {
      if (file.includes(`${join('data', 'default', 'ent')}`) || file.includes(`${join('data', 'product', 'ent')}`)) continue;
      walk(file);
    } else if (entry.endsWith('.go')) {
      sourceFiles.push(file);
    }
  }
}
walk(join(root, 'server'));
const forbidden = /(github\.com\/go-sql-driver\/mysql|NewOutboxRepository|type Dispatcher|NewDispatcher)/;
const violations = sourceFiles.filter((file) => forbidden.test(readFileSync(file, 'utf8')));
if (violations.length) {
  console.error(`发现已移除架构的代码引用: ${violations.join(', ')}`);
  process.exit(1);
}
const invalidImports = sourceFiles.filter((file) => /"(?:app-api\/|project\.com\/pkg\/(?:config|database))/.test(readFileSync(file, 'utf8')));
if (invalidImports.length) {
  console.error(`发现未迁移的导入路径: ${invalidImports.join(', ')}`);
  process.exit(1);
}
const localTimeViolations = sourceFiles.filter(
  (file) => !file.includes(`${join('server', 'tests')}`) && !file.endsWith('_test.go') && /\btime\.Local\b/.test(readFileSync(file, 'utf8')),
);
if (localTimeViolations.length) {
  console.error(`生产代码禁止直接使用 time.Local，请统一使用 conf.Analytics.Location(): ${localTimeViolations.join(', ')}`);
  process.exit(1);
}
console.log('PostgreSQL、直连消息与无容器架构校验通过。');
