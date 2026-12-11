import { readdirSync, readFileSync } from 'node:fs';
import { dirname, extname, join, relative, resolve, sep } from 'node:path';

const appRoot = resolve(import.meta.dirname, '..');
const packageJson = JSON.parse(readFileSync(join(appRoot, 'package.json'), 'utf8'));
const dependencies = { ...packageJson.dependencies, ...packageJson.devDependencies };
const trackedFiles = collectFiles(appRoot).filter((filePath) => {
  const relativePath = relative(appRoot, filePath).replaceAll('\\', '/');
  return !relativePath.startsWith('dist/') && !relativePath.startsWith('node_modules/');
});
const importFiles = trackedFiles.filter((filePath) =>
  ['.ts', '.tsx', '.mts', '.cts', '.js', '.jsx', '.mjs', '.cjs', '.vue'].includes(
    extname(filePath),
  ),
);
const sourceFiles = trackedFiles.filter((filePath) => {
  const relativePath = relative(appRoot, filePath).replaceAll('\\', '/');
  return (
    !relativePath.startsWith('scripts/') &&
    ['.ts', '.tsx', '.mts', '.cts', '.js', '.jsx', '.vue', '.css'].includes(extname(filePath))
  );
});
const failures = [];

if (packageJson.workspaces) {
  failures.push('apps/web must not declare npm workspaces.');
}

if (packageJson.dependencies?.['element-plus'] || packageJson.devDependencies?.['element-plus']) {
  failures.push('apps/web must not depend on Element Plus.');
}

if (packageJson.dependencies?.['@project/api-client'] !== 'file:packages/api-client') {
  failures.push(
    'apps/web must resolve its private @project/api-client with file:packages/api-client.',
  );
}

for (const [name, version] of Object.entries(dependencies)) {
  if (typeof version !== 'string') continue;
  if (version.startsWith('workspace:')) {
    failures.push(`apps/web must not resolve workspace dependencies: ${name}@${version}.`);
  }
  if (
    version.startsWith('file:') &&
    !(name === '@project/api-client' && version === 'file:packages/api-client')
  ) {
    failures.push(`apps/web must not resolve external file dependencies: ${name}@${version}.`);
  }
}

for (const filePath of importFiles) {
  const content = readFileSync(filePath, 'utf8');
  const relativePath = relative(appRoot, filePath).replaceAll('\\', '/');

  for (const specifier of importSpecifiers(content)) {
    if (specifier.startsWith('.')) {
      const resolved = resolve(dirname(filePath), specifier);
      if (!isWithin(appRoot, resolved)) {
        failures.push(
          `${relativePath} resolves ${specifier} outside apps/web: ${relative(appRoot, resolved)}.`,
        );
      }
    } else if (
      specifier.startsWith('/') ||
      specifier === '@project/admin' ||
      specifier.startsWith('@project/admin/') ||
      specifier.includes('apps/admin') ||
      specifier.includes('frontend/packages')
    ) {
      failures.push(
        `${relativePath} imports another frontend application or root runtime package.`,
      );
    }
  }
}

for (const filePath of sourceFiles) {
  const content = readFileSync(filePath, 'utf8');
  const relativePath = relative(appRoot, filePath).replaceAll('\\', '/');

  if (/['"]element-plus(?:\/|['"])/.test(content)) {
    failures.push(`${relativePath} references Element Plus.`);
  }

  if (
    relativePath.includes('/pc/') &&
    /(?:from\s*|import\s*\()[^'"\n]*['"][^'"]*\/mobile\//.test(content)
  ) {
    failures.push(`${relativePath} imports Mobile presentation from PC presentation.`);
  }

  if (
    relativePath.includes('/mobile/') &&
    /(?:from\s*|import\s*\()[^'"\n]*['"][^'"]*\/pc\//.test(content)
  ) {
    failures.push(`${relativePath} imports PC presentation from Mobile presentation.`);
  }

  if (
    relativePath.startsWith('src/shared/') &&
    /(?:from\s*|import\s*\()[^'"\n]*['"][^'"]*\/(?:pc|mobile)\//.test(content)
  ) {
    failures.push(`${relativePath} imports terminal presentation from shared logic.`);
  }
}

const routeRegistry = readFileSync(join(appRoot, 'src/router/routes.ts'), 'utf8');
if (!routeRegistry.includes('pc:') || !routeRegistry.includes('mobile:')) {
  failures.push('src/router/routes.ts must register both PC and Mobile route views.');
}

if (failures.length > 0) {
  throw new Error(
    `Web isolation check failed:\n${failures.map((failure) => `- ${failure}`).join('\n')}`,
  );
}

function collectFiles(directory) {
  return readdirSync(directory, { withFileTypes: true })
    .filter((entry) => !['node_modules', 'dist', 'coverage'].includes(entry.name))
    .flatMap((entry) => {
      const entryPath = join(directory, entry.name);
      return entry.isDirectory() ? collectFiles(entryPath) : [entryPath];
    });
}

function importSpecifiers(content) {
  const specifiers = [];
  const patterns = [
    // Static import/export declarations are resolved at build time and stay inside Web.
    /\b(?:import|export)\s+(?:type\s+)?(?:[^'";]*?\s+from\s*)?['"]([^'"]+)['"]/g,
    /\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)/g,
    // Dynamic imports with literal specifiers have the same application boundary.
    /\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)/g,
  ];

  for (const pattern of patterns) {
    for (const match of content.matchAll(pattern)) specifiers.push(match[1]);
  }
  return specifiers;
}

function isWithin(directory, candidate) {
  const prefix = directory.endsWith(sep) ? directory : `${directory}${sep}`;
  return candidate === directory || candidate.startsWith(prefix);
}
