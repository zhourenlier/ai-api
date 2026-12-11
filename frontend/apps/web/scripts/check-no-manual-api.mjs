import { readdirSync, readFileSync } from 'node:fs';
import { extname, join, relative, resolve } from 'node:path';

const appRoot = resolve(import.meta.dirname, '..');
const sourceRoot = resolve(appRoot, 'src');
const sourceFiles = collectFiles(sourceRoot).filter((filePath) =>
  ['.ts', '.vue'].includes(extname(filePath)),
);
const directTransport = /\bfetch\s*\(|\baxios(?:\s*\(|\s*\.)/;
const offenders = sourceFiles.filter((filePath) =>
  directTransport.test(readFileSync(filePath, 'utf8')),
);

if (offenders.length > 0) {
  throw new Error(
    `Business source must use @project/api-client instead of direct HTTP:\n${offenders
      .map((filePath) => `- ${relative(appRoot, filePath)}`)
      .join('\n')}`,
  );
}

function collectFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const entryPath = join(directory, entry.name);
    return entry.isDirectory() ? collectFiles(entryPath) : [entryPath];
  });
}
