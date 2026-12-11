import { existsSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const schema = join(process.cwd(), 'data', 'default', 'ent', 'schema');
if (!existsSync(schema)) {
  console.error('缺少 Ent schema 目录。');
  process.exit(1);
}
const models = readdirSync(schema).filter((file) => file.endsWith('.go'));
if (models.length === 0) console.log('尚无业务 Ent 模型；跳过生成一致性校验。');
else {
  const output = join(process.cwd(), 'data', 'default', 'ent');
  const missing = models
    .map((file) => file.replace(/_/g, '').replace(/\.go$/, '.go'))
    .filter((file) => !readdirSync(output).includes(file));
  if (missing.length) {
    console.error(`Ent 生成代码缺失: ${missing.join(', ')}。请运行 go generate ./data/default/ent。`);
    process.exit(1);
  }
  console.log(`Ent 生成代码校验通过（${models.length} 个模型）。`);
}
