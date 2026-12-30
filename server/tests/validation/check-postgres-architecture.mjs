import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';

const root = existsSync('server/go.mod') ? '.' : '..';
const forbiddenFiles = [
  'deploy/docker-compose.dev.yml',
  'server/data/default/outbox_repository.go',
  'server/services/worker/internal/worker/dispatcher.go',
];
const present = forbiddenFiles.filter((file) => existsSync(join(root, file)));
if (present.length) {
  console.error(`不允许保留的基础设施或 Outbox 文件: ${present.join(', ')}`);
  process.exit(1);
}

// 校验容器化安全边界（见 ADR 0008）：禁止编排基础设施 Compose 文件、禁止 Dockerfile 自动迁移或打入真实配置/密钥。
const composeFiles = [];
const dockerFiles = [];
const ignoredDirs = new Set(['.git', 'node_modules', 'dist', 'coverage', '.vite', '.cache']);
function walkContainerFiles(directory) {
  for (const entry of readdirSync(directory)) {
    if (ignoredDirs.has(entry)) continue;
    const full = join(directory, entry);
    const stat = statSync(full);
    if (stat.isDirectory()) {
      walkContainerFiles(full);
      continue;
    }
    const lower = entry.toLowerCase();
    if (/^(?:docker-)?compose.*\.ya?ml$/.test(lower)) {
      composeFiles.push(full);
    } else if (lower === 'dockerfile' || lower.startsWith('dockerfile.') || lower.endsWith('.dockerfile')) {
      dockerFiles.push(full);
    }
  }
}
walkContainerFiles(root);
if (composeFiles.length) {
  console.error(`禁止在仓库编排基础设施容器（Compose 文件，见 ADR 0008）: ${composeFiles.join(', ')}`);
  process.exit(1);
}
for (const file of dockerFiles) {
  const lines = readFileSync(file, 'utf8').split(/\r?\n/);
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line || line.startsWith('#')) continue;
    if (/^(?:ENTRYPOINT|CMD)\b/i.test(line) && (/\bmigrate\b.*(?:&&|;)|(?:&&|;).*\bmigrate\b/i.test(line))) {
      console.error(`${file}: 禁止在容器启动入口中自动串联数据库迁移（见 ADR 0008）: ${line}`);
      process.exit(1);
    }
    if (/^(?:COPY|ADD)\b/i.test(line)) {
      const normalized = line.replace(/config\.example\.yaml/gi, '');
      if (/(?:config\.ya?ml|\.pem\b|\.key\b|(?:^|\s|\/)\.env(?:\b|\.))/.test(normalized)) {
        console.error(`${file}: 禁止向镜像拷贝真实配置或密钥文件（见 ADR 0008）: ${line}`);
        process.exit(1);
      }
    }
  }
  const ignoreCandidates = [join(dirname(file), '.dockerignore'), join(root, '.dockerignore')];
  const ignoreFile = ignoreCandidates.find((candidate) => existsSync(candidate));
  if (!ignoreFile) {
    console.error(`${file}: 存在应用镜像构建文件时必须在上下文目录或仓库根目录提供 .dockerignore（${basename(file)}）。`);
    process.exit(1);
  }
  const ignoreContent = readFileSync(ignoreFile, 'utf8');
  if (!/config\.ya?ml/.test(ignoreContent) || !/\.pem/.test(ignoreContent)) {
    console.error(`${ignoreFile}: .dockerignore 必须显式忽略 config.yaml 与 *.pem 敏感文件。`);
    process.exit(1);
  }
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
console.log('PostgreSQL、直连消息与外部托管基础设施架构校验通过。');
