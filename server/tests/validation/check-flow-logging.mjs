import { readFileSync } from 'node:fs';

const middleware =
  readFileSync('server/services/common/middleware.go', 'utf8') +
  '\n' +
  readFileSync('server/pkg/logging/logging.go', 'utf8');
const required = ['request_id', 'service', 'action', 'result', 'code', 'duration_ms'];
const missing = required.filter((field) => !middleware.includes(`"${field}"`));
if (missing.length) {
  console.error(`流程日志中缺少字段: ${missing.join(', ')}`);
  process.exit(1);
}
const worker = readFileSync('server/services/worker/consumer/consumer.go', 'utf8');
const messageFields = ['message_id', 'event_type', 'correlation_id'];
const missingMessageFields = messageFields.filter((field) => !worker.includes(`"${field}"`));
if (missingMessageFields.length) {
  console.error(`Worker 流程日志中缺少字段: ${missingMessageFields.join(', ')}`);
  process.exit(1);
}
console.log('流程日志字段校验通过。');
