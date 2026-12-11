import { existsSync, readFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';

const changelog = 'docs/CHANGELOG.md';
const content = existsSync(changelog) ? readFileSync(changelog, 'utf8') : '';
const required = ['需求/业务域编号', '变更范围', 'API/数据/权限/消息影响', '验证', '流程日志与性能影响', '风险和回滚'];
const absent = required.filter((item) => !content.includes(item));
if (!/^## \[\d{4}-\d{2}-\d{2}\] .+ — .+/m.test(content) || absent.length) {
  console.error(`docs/CHANGELOG.md 缺少带日期的条目或必填字段: ${absent.join(', ')}`);
  process.exit(1);
}

const base = process.env.BASE_REF;
if (base && !/^0+$/.test(base)) {
  const changed = execFileSync('git', ['diff', '--name-only', `${base}...HEAD`], { encoding: 'utf8' })
    .split(/\r?\n/)
    .filter(Boolean);
  const core = changed.some((file) => /^(frontend\/(apps|packages)|server\/(cmd|services|data|pkg|conf|third_party))\//.test(file));
  if (core && !changed.includes(changelog)) {
    console.error('检测到核心代码改动，但 docs/CHANGELOG.md 未在同一变更集中更新。');
    process.exit(1);
  }
}
console.log('核心业务更新日志校验通过。');
