import { readFileSync, rmSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import prettier from 'prettier';

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const appRoot = resolve(scriptDirectory, '../..');
const repositoryRoot = resolve(appRoot, '../../..');
const schemaPath = resolve(repositoryRoot, 'server/third_party/openapi/openapi.yaml');
const generatedPath = resolve(appRoot, 'packages/api-client/src/generated.ts');
const temporaryDirectory = mkdtempSync(join(tmpdir(), 'project-admin-openapi-'));
const temporaryOutput = join(temporaryDirectory, 'generated.ts');
const openapiEntry = fileURLToPath(import.meta.resolve('openapi-typescript'));
const cliPath = resolve(dirname(openapiEntry), '../bin/cli.js');

try {
  const generation = spawnSync(process.execPath, [cliPath, schemaPath, '-o', temporaryOutput], {
    cwd: appRoot,
    encoding: 'utf8',
  });

  if (generation.status !== 0) {
    throw new Error(generation.stderr || generation.error?.message || 'OpenAPI generation failed.');
  }

  const expected = await prettier.format(readFileSync(temporaryOutput, 'utf8'), {
    parser: 'typescript',
    singleQuote: true,
    semi: true,
    printWidth: 100,
  });
  const actual = readFileSync(generatedPath, 'utf8');

  if (actual !== expected) {
    throw new Error(
      'packages/api-client/src/generated.ts is out of date. Run npm run api:generate from frontend/apps/admin.',
    );
  }

  console.log('Admin OpenAPI generated types are up to date.');
} finally {
  rmSync(temporaryDirectory, { force: true, recursive: true });
}
