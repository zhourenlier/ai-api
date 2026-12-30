#!/usr/bin/env node
/**
 * 模块说明：跨平台（Windows / Linux / macOS）零外部 Task CLI 依赖的全量门禁执行器。
 * 与 Taskfile.yml 的 `task validate` 保持 1:1 等效，支持在未安装 go-task 的 Windows 开发机直接一键运行：
 *   - 全量发布前门禁：node scripts/validate.mjs  （或 powershell -ExecutionPolicy Bypass -File scripts/validate.ps1）
 *   - 按分组快速校验：node scripts/validate.mjs --only=docs,server,wire
 */
import { spawnSync } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const isWin = process.platform === 'win32';
const npmBin = 'npm';

function runStepCommand(cmd, args, cwd) {
  if (isWin && cmd === 'npm') {
    return spawnSync(process.env.ComSpec || 'cmd.exe', ['/d', '/s', '/c', 'npm', ...args], {
      cwd,
      stdio: 'inherit',
    });
  }
  return spawnSync(cmd, args, { cwd, stdio: 'inherit' });
}

const STAGES = {
  docs: [
    { label: '目录中文 README 校验', cmd: 'node', args: ['server/tests/validation/check-docs.mjs'] },
    { label: 'CHANGELOG 格式与日期校验', cmd: 'node', args: ['server/tests/validation/check-changelog.mjs'] },
  ],
  server: [
    { label: 'Go 源码格式化校验', cwd: 'server', cmd: 'node', args: ['tests/validation/check-go-format.mjs'] },
    { label: 'Go 静态分析 (go vet)', cwd: 'server', cmd: 'go', args: ['vet', './...'] },
    { label: '双库 Ent Schema 校验', cwd: 'server', cmd: 'node', args: ['tests/validation/check-ent-schema.mjs'] },
    { label: 'PostgreSQL 架构与基础设施边界校验', cwd: 'server', cmd: 'node', args: ['tests/validation/check-postgres-architecture.mjs'] },
    { label: 'Provider 分层边界校验', cwd: 'server', cmd: 'node', args: ['tests/validation/check-provider-boundaries.mjs'] },
    { label: '全仓 Go 中文职责注释门禁', cwd: 'server', cmd: 'go', args: ['run', './tests/validation/check-business-comments.go'] },
    { label: 'Go 代码规模与嵌套深度门禁', cwd: 'server', cmd: 'go', args: ['run', './tests/validation/check-code-limits.go'] },
    { label: 'Go 导入依赖图与事务边界门禁', cwd: 'server', cmd: 'go', args: ['run', './tests/validation/check-import-boundaries.go'] },
    { label: 'Go 上下文键常量化与 Handler/路由约定门禁', cwd: 'server', cmd: 'go', args: ['run', './tests/validation/check-handler-conventions.go'] },
    { label: 'OpenAPI 契约与 Gin 路由一致性门禁', cwd: 'server', cmd: 'go', args: ['run', './tests/validation/check-contract.go'] },
    { label: '高置信密钥泄漏扫描', cwd: 'server', cmd: 'node', args: ['tests/validation/check-secrets.mjs'] },
  ],
  wire: [
    { label: '四服务 Wire 生成文件校验', cmd: 'node', args: ['server/tests/validation/check-wire.mjs'] },
  ],
  frontend: [
    { label: '双端前端代码规模与复杂度门禁', cmd: 'node', args: ['server/tests/validation/check-frontend-limits.mjs'] },
    { label: '前端交互与产品作用域刷新约定门禁', cmd: 'node', args: ['server/tests/validation/check-frontend-conventions.mjs'] },
    { label: 'Admin 格式校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'format:check'] },
    { label: 'Admin Lint 校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'lint'] },
    { label: 'Admin TypeScript 类型校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'typecheck'] },
    { label: 'Admin OpenAPI 客户端一致性校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'api:check'] },
    { label: 'Admin 禁用手写请求校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'api:no-manual-request:check'] },
    { label: 'Admin 应用物理隔离校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'isolation:check'] },
    { label: 'Admin 单元测试', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'test'] },
    { label: 'Admin 生产构建校验', cwd: 'frontend/apps/admin', cmd: npmBin, args: ['run', 'build'] },
    { label: 'Web 格式校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'format:check'] },
    { label: 'Web Lint 校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'lint'] },
    { label: 'Web TypeScript 类型校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'typecheck'] },
    { label: 'Web OpenAPI 客户端一致性校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'api:check'] },
    { label: 'Web 禁用手写请求校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'api:no-manual-request:check'] },
    { label: 'Web 应用物理隔离校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'isolation:check'] },
    { label: 'Web 单元测试', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'test'] },
    { label: 'Web 生产构建校验', cwd: 'frontend/apps/web', cmd: npmBin, args: ['run', 'build'] },
  ],
  test: [
    { label: '后端全量测试 (go test -race ./...)', cwd: 'server', cmd: 'go', args: ['test', '-race', '-count=1', './...'] },
  ],
  flow: [
    { label: '结构化流程日志文档与规范校验', cmd: 'node', args: ['server/tests/validation/check-flow-logging.mjs'] },
  ],
  perf: [
    { label: '性能分析文档与基准入口校验', cmd: 'node', args: ['server/tests/validation/check-performance.mjs'] },
  ],
};

function parseSelectedStages(argv) {
  const onlyArg = argv.find((arg) => arg.startsWith('--only='));
  if (!onlyArg) return Object.keys(STAGES);
  const requested = onlyArg
    .slice('--only='.length)
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
  for (const name of requested) {
    if (!STAGES[name]) {
      console.error(`未知校验阶段 "${name}"，可选阶段: ${Object.keys(STAGES).join(', ')}`);
      process.exit(1);
    }
  }
  return requested;
}

const selectedStages = parseSelectedStages(process.argv.slice(2));
const startedAt = Date.now();
let totalSteps = 0;

for (const stageName of selectedStages) {
  console.log(`\n=== [${stageName}] ===`);
  for (const step of STAGES[stageName]) {
    totalSteps += 1;
    const stepCwd = step.cwd ? resolve(repoRoot, step.cwd) : repoRoot;
    console.log(`-> ${step.label}`);
    const result = runStepCommand(step.cmd, step.args, stepCwd);
    if (result.error) {
      console.error(`执行失败 (${step.label}): ${result.error.message}`);
      process.exit(1);
    }
    if (result.status !== 0) {
      console.error(`门禁未通过: [${stageName}] ${step.label} (exit=${result.status})`);
      process.exit(result.status ?? 1);
    }
  }
}

const elapsedSec = ((Date.now() - startedAt) / 1000).toFixed(1);
console.log(`\n全部 ${totalSteps} 项门禁校验通过（耗时 ${elapsedSec}s）。`);
