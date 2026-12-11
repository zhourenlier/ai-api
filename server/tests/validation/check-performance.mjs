import { existsSync, readFileSync } from 'node:fs';

const documents = ['server/docs/06-performance-analysis.md', 'frontend/docs/06-performance-analysis.md'];
for (const document of documents) {
  if (!existsSync(document)) {
    console.error(`缺少性能分析文档: ${document}`);
    process.exit(1);
  }
  const content = readFileSync(document, 'utf8');
  const required = ['数据规模', '并发', 'P50', 'P95', '错误率', '瓶颈'];
  const missing = required.filter((item) => !content.includes(item));
  if (missing.length) {
    console.error(`${document} 缺少性能字段: ${missing.join(', ')}`);
    process.exit(1);
  }
}
console.log('性能分析文档校验通过。');
