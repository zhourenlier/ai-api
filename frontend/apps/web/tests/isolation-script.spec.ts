import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { spawnSync } from 'node:child_process';
import { describe, expect, it } from 'vitest';

const appRoot = resolve(import.meta.dirname, '..');
const isolationScript = join(appRoot, 'scripts/check-isolation.mjs');

describe('Web isolation validation', () => {
  it.each([
    ['const loadAdmin = re', "quire('../../../admin/src/main');"].join(''),
    ['import ', "'../../../admin/src/main';"].join(''),
    ['const loadAdmin = () => im', "port('../../../admin/src/main');"].join(''),
    ['export { default as admin } from ', "'../../../admin/src/main';"].join(''),
  ])('rejects a relative import that escapes the Web application: %s', (source) => {
    const fixtureRoot = mkdtempSync(join(tmpdir(), 'project-web-isolation-'));
    try {
      mkdirSync(join(fixtureRoot, 'scripts'), { recursive: true });
      mkdirSync(join(fixtureRoot, 'src/router'), { recursive: true });
      copyFileSync(isolationScript, join(fixtureRoot, 'scripts/check-isolation.mjs'));
      writeFileSync(
        join(fixtureRoot, 'package.json'),
        JSON.stringify({ dependencies: { '@project/api-client': 'file:packages/api-client' } }),
        'utf8',
      );
      writeFileSync(
        join(fixtureRoot, 'src/router/routes.ts'),
        'export const routes = { pc: true, mobile: true };',
        'utf8',
      );
      writeFileSync(join(fixtureRoot, 'src/escape.ts'), source, 'utf8');

      const result = spawnSync(process.execPath, ['scripts/check-isolation.mjs'], {
        cwd: fixtureRoot,
        encoding: 'utf8',
      });

      expect(result.status).not.toBe(0);
      expect(`${result.stdout}${result.stderr}`).toContain('outside apps/web');
    } finally {
      rmSync(fixtureRoot, { force: true, recursive: true });
    }
  });
});
