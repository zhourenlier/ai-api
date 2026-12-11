import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { spawnSync } from 'node:child_process';
import { execPath } from 'node:process';
import { describe, expect, it } from 'vitest';

const script = resolve(import.meta.dirname, '../scripts/validation/check-isolation.mjs');

describe('Admin isolation gate', () => {
  it.each([
    ['import ', "'../../../web/src/main';"].join(''),
    ['export { default } from ', "'../../../web/src/main';"].join(''),
    ['const load = () => im', "port('../../../web/src/main');"].join(''),
    ['const load = re', "quire('../../../web/src/main');"].join(''),
  ])('rejects imports outside this application: %s', (source) => {
    const root = mkdtempSync(join(tmpdir(), 'admin-isolation-'));
    try {
      mkdirSync(join(root, 'scripts/validation'), { recursive: true });
      mkdirSync(join(root, 'src'));
      copyFileSync(script, join(root, 'scripts/validation/check-isolation.mjs'));
      writeFileSync(
        join(root, 'package.json'),
        JSON.stringify({ dependencies: { '@project/api-client': 'file:packages/api-client' } }),
      );
      writeFileSync(join(root, 'src/escape.ts'), source);
      const result = spawnSync(execPath, [join(root, 'scripts/validation/check-isolation.mjs')], {
        cwd: root,
        encoding: 'utf8',
      });
      expect(result.status).not.toBe(0);
      expect(result.stderr).toContain('越出 Admin 应用边界');
    } finally {
      rmSync(root, { force: true, recursive: true });
    }
  });
});
