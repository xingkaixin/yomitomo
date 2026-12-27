import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const desktopDir = join(repoRoot, 'apps/desktop');
const rustManifestPath = join(desktopDir, 'native/yomitomo-embed/Cargo.toml');
const noticesPath = join(repoRoot, 'THIRD_PARTY_NOTICES.md');
const desktopPackageName = '@yomitomo/desktop';
const pnpmLicenseFilter = `${desktopPackageName}...`;
// Vite bundles desktop devDependencies imported by the renderer, so every desktop
// devDependency counts as shipped except these build and test packages.
const desktopToolPackages = [
  '@tailwindcss/postcss',
  '@vitejs/plugin-react',
  'postcss',
  'vite',
  'vitest',
];
// Type declarations and the compiler are never packaged, even when a runtime package lists them
// as a dependency or an optional peer.
const typePackages = ['@types/*', '@cloudflare/workers-types', 'typescript'];
const vendorRoots = ['apps/desktop/src/renderer/src/vendor'];
const fontNoticePaths = ['apps/desktop/resources/licenses/fonts/THIRD_PARTY_FONT_NOTICES.md'];
const goTargets = [
  { goos: 'darwin', goarch: 'arm64' },
  { goos: 'windows', goarch: 'amd64' },
];
const checkOnly = process.argv.includes('--check');

const notices = renderNotices([
  ...licenseEntries(
    // pnpm 12's licenses --prod omits transitive optional dependencies, including native binaries.
    pnpmJson(['licenses', 'list', '--json', '--filter', pnpmLicenseFilter]),
    shippedVersions(
      pnpmJson(['list', '--depth', 'Infinity', '--json', '--filter', pnpmLicenseFilter]),
      desktopRuntimeDependencies,
    ),
  ),
  ...goModuleEntries(),
  ...rustCrateEntries(),
  ...vendorEntries(),
  ...fontEntries(),
]);

if (checkOnly) {
  const current = existsSync(noticesPath) ? readFileSync(noticesPath, 'utf8') : '';
  if (current !== notices) {
    console.error('THIRD_PARTY_NOTICES.md is out of date. Run pnpm licenses:generate.');
    process.exit(1);
  }
} else {
  writeFileSync(noticesPath, notices);
}

function licenseEntries(licensesByType, shipped) {
  return Object.entries(licensesByType).flatMap(([license, packages]) =>
    packages.flatMap((item) => {
      const versions = item.versions.filter((version) => shipped.has(`${item.name}@${version}`));
      if (versions.length === 0) return [];
      return [
        {
          name: item.name,
          versions: normalizeVersions(versions),
          license: item.license || license,
          homepage: item.homepage || '',
        },
      ];
    }),
  );
}

function desktopRuntimeDependencies(project) {
  const dependencies = dependencyEntries(project);
  if (project.name !== desktopPackageName) return dependencies;

  return [
    ...dependencies,
    ...dependencyEntries(project, ['devDependencies']).filter(
      ([name]) => !matchesPackage(name, desktopToolPackages),
    ),
  ];
}

function matchesPackage(name, patterns) {
  return patterns.some((pattern) =>
    pattern.endsWith('/*') ? name.startsWith(pattern.slice(0, -1)) : name === pattern,
  );
}

function shippedVersions(projects, rootDependencies) {
  // pnpm list prints a package's children at only one of its occurrences.
  const childrenByPath = new Map();
  const pending = projects.flatMap((project) =>
    dependencyEntries(project, ['dependencies', 'optionalDependencies', 'devDependencies']),
  );
  for (const [, node] of pending) {
    const children = dependencyEntries(node);
    childrenByPath.set(node.path, [...(childrenByPath.get(node.path) || []), ...children]);
    pending.push(...children);
  }

  const versions = new Set();
  const visitedPaths = new Set();
  const queue = projects.flatMap(rootDependencies);
  for (const [name, node] of queue) {
    // Workspace links also list their devDependencies; each workspace project is its own root.
    if (node.version.startsWith('link:') || matchesPackage(name, typePackages)) continue;
    if (visitedPaths.has(node.path)) continue;
    visitedPaths.add(node.path);
    versions.add(`${name}@${node.version}`);
    queue.push(...childrenByPath.get(node.path));
  }
  return versions;
}

function dependencyEntries(node, groups = ['dependencies', 'optionalDependencies']) {
  return groups.flatMap((group) => Object.entries(node[group] || {}));
}

function pnpmJson(args) {
  return JSON.parse(
    execFileSync(process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm', args, {
      cwd: repoRoot,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'inherit'],
    }),
  );
}

function goModuleEntries() {
  const modules = new Map();
  for (const { goos, goarch } of goTargets) {
    const output = execFileSync(
      'go',
      [
        'list',
        '-deps',
        '-f',
        '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}\t{{.Module.Version}}\t{{.Module.Dir}}{{end}}{{end}}',
        './cmd/yomitomo',
      ],
      {
        cwd: desktopDir,
        encoding: 'utf8',
        env: { ...process.env, CGO_ENABLED: '0', GOOS: goos, GOARCH: goarch },
        stdio: ['ignore', 'pipe', 'inherit'],
      },
    );
    for (const line of output.split('\n')) {
      const trimmed = line.trim();
      if (!trimmed) continue;
      const [modPath, version, dir] = trimmed.split('\t');
      if (!modPath || !version || modules.has(modPath)) continue;
      modules.set(modPath, {
        name: modPath,
        versions: version,
        license: detectDirectoryLicense(dir, modPath),
        homepage: goModuleHomepage(modPath),
      });
    }
  }
  return [...modules.values()];
}

function detectDirectoryLicense(dir, label) {
  if (!dir || !existsSync(dir)) {
    throw new Error(
      `Missing module directory for ${label}. Run "go mod download" in apps/desktop.`,
    );
  }
  const licenseFile = readdirSync(dir)
    .filter((name) => /^(license|copying|unlicense)/i.test(name))
    .sort((a, b) => a.length - b.length || a.localeCompare(b))[0];
  if (!licenseFile) {
    throw new Error(`No LICENSE file found for Go module ${label} in ${dir}`);
  }
  const text = readFileSync(join(dir, licenseFile), 'utf8');
  const spdx = text.match(/SPDX-License-Identifier:\s*([^\r\n]+)/i)?.[1]?.trim();
  if (spdx) return spdx;
  if (/Apache License[\s\S]{0,80}Version 2\.0/i.test(text)) return 'Apache-2.0';
  if (/Permission is hereby granted, free of charge/i.test(text)) return 'MIT';
  if (/Permission to use, copy, modify, and\/or distribute this software/i.test(text)) return 'ISC';
  if (/Redistribution and use in source and binary forms/i.test(text)) {
    return /Neither the name of/i.test(text) ? 'BSD-3-Clause' : 'BSD-2-Clause';
  }
  if (/Mozilla Public License Version 2\.0/i.test(text)) return 'MPL-2.0';
  if (/This is free and unencumbered software released into the public domain/i.test(text)) {
    return 'Unlicense';
  }
  throw new Error(
    `Could not identify license for Go module ${label} from ${join(dir, licenseFile)}`,
  );
}

function goModuleHomepage(modPath) {
  if (modPath.startsWith('github.com/')) {
    const parts = modPath.split('/');
    if (parts.length >= 3) return `https://${parts.slice(0, 3).join('/')}`;
  }
  return `https://pkg.go.dev/${modPath}`;
}

function rustCrateEntries() {
  const meta = JSON.parse(
    execFileSync(
      'cargo',
      ['metadata', '--format-version', '1', '--locked', '--manifest-path', rustManifestPath],
      {
        cwd: repoRoot,
        encoding: 'utf8',
        maxBuffer: 32 * 1024 * 1024,
        stdio: ['ignore', 'pipe', 'inherit'],
      },
    ),
  );
  const pkgById = new Map(meta.packages.map((pkg) => [pkg.id, pkg]));
  const nodeById = new Map((meta.resolve?.nodes || []).map((node) => [node.id, node]));
  const rootId = meta.resolve?.root;
  if (!rootId || !nodeById.has(rootId)) {
    throw new Error('Could not resolve root package from cargo metadata.');
  }

  // Walk normal and build dependencies only; dev-dependencies are never shipped.
  const reachable = new Set();
  const stack = [rootId];
  while (stack.length > 0) {
    const id = stack.pop();
    if (reachable.has(id)) continue;
    reachable.add(id);
    const node = nodeById.get(id);
    if (!node) continue;
    for (const dep of node.deps || []) {
      const shippedKind = (dep.dep_kinds || []).some((k) => k.kind === null || k.kind === 'build');
      if (shippedKind && !reachable.has(dep.pkg)) stack.push(dep.pkg);
    }
  }

  const grouped = new Map();
  for (const id of reachable) {
    const pkg = pkgById.get(id);
    if (!pkg || pkg.source === null) continue;
    const license = normalizeRustLicense(pkg);
    const homepage = cleanHomepage(
      pkg.homepage || pkg.repository || `https://crates.io/crates/${pkg.name}`,
    );
    const key = `${pkg.name}\0${license}`;
    const existing = grouped.get(key);
    if (existing) {
      if (!existing.versions.includes(pkg.version)) existing.versions.push(pkg.version);
      if (!existing.homepage && homepage) existing.homepage = homepage;
    } else {
      grouped.set(key, {
        name: `cargo:${pkg.name}`,
        versions: [pkg.version],
        license,
        homepage,
      });
    }
  }
  return [...grouped.values()].map((item) => ({
    ...item,
    versions: item.versions.sort().join(', '),
  }));
}

function normalizeRustLicense(pkg) {
  if (pkg.license) return pkg.license.trim().replace(/\s*\/\s*/g, ' OR ');
  if (pkg.license_file && pkg.manifest_path) {
    const filePath = join(dirname(pkg.manifest_path), pkg.license_file);
    if (existsSync(filePath)) return detectDirectoryLicense(dirname(filePath), pkg.name);
  }
  throw new Error(`Missing license metadata for Rust crate ${pkg.name}@${pkg.version}`);
}

function cleanHomepage(url) {
  return String(url || '')
    .trim()
    .replace(/\.git$/, '');
}

function vendorEntries() {
  return vendorRoots.flatMap((root) => {
    const absoluteRoot = join(repoRoot, root);
    if (!existsSync(absoluteRoot)) return [];

    return readdirSync(absoluteRoot)
      .map((name) => join(absoluteRoot, name))
      .filter((path) => statSync(path).isDirectory())
      .map(vendorEntry)
      .filter(Boolean);
  });
}

function vendorEntry(path) {
  const upstreamPath = join(path, 'UPSTREAM.md');
  if (!existsSync(upstreamPath)) return null;

  const upstream = readFileSync(upstreamPath, 'utf8');
  const source = field(upstream, 'Source');
  const license = field(upstream, 'License');
  if (!source || !license) return null;

  const commit = field(upstream, 'Commit');
  return {
    name: basename(path),
    versions: commit ? `vendored ${commit.slice(0, 7)}` : 'vendored',
    license,
    homepage: source,
  };
}

function fontEntries() {
  return fontNoticePaths.flatMap((noticePath) => {
    const absolutePath = join(repoRoot, noticePath);
    if (!existsSync(absolutePath)) return [];

    return parseFontNotice(readFileSync(absolutePath, 'utf8'));
  });
}

function parseFontNotice(markdown) {
  const entries = [];
  let current;

  for (const line of markdown.split('\n')) {
    const heading = line.match(/^##\s+(.+)$/);
    if (heading) {
      if (current) entries.push(current);
      current = { name: heading[1], body: [] };
    } else if (current) {
      current.body.push(line);
    }
  }
  if (current) entries.push(current);

  return entries
    .map((entry) => {
      const body = entry.body.join('\n');
      return {
        name: entry.name,
        versions: field(body, 'Version') || 'bundled',
        license: normalizeFontLicense(field(body, 'License')),
        homepage: field(body, 'Source'),
      };
    })
    .filter((item) => item.name && item.license);
}

function renderNotices(entries) {
  const sortedEntries = [...entries].sort(compareEntries);
  const summaryRows = [...licenseCounts(sortedEntries).entries()]
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([license, count]) => `| ${license} | ${count} |`);
  const packageRows = sortedEntries.map(
    (item) =>
      `| ${item.name} | ${item.versions} | ${item.license} | ${homepageCell(item.homepage)} |`,
  );

  return `# Third Party Notices

This file lists third-party packages, Go modules, Rust crates, vendored components, and bundled fonts distributed with Yomitomo Desktop.
It is generated from pnpm, Go, Cargo, vendor upstream, and bundled font metadata with:

\`\`\`bash
pnpm licenses:generate
\`\`\`

The project source code is licensed under MIT. Third-party packages, Go modules, Rust crates, vendored components, and bundled fonts remain under their own licenses.

pnpm packages are the dependency closures of:

- \`${desktopPackageName}\` dependencies and the devDependencies bundled into the app
- the \`dependencies\` of workspace packages matched by \`${pnpmLicenseFilter}\`

Go modules are the linked dependency closures of \`apps/desktop/cmd/yomitomo\` across macOS (\`darwin/arm64\`) and Windows (\`windows/amd64\`).

Rust crates are the normal and build dependency closures of \`apps/desktop/native/yomitomo-embed\`.

Desktop devDependencies used only to build or test the app are excluded:

${desktopToolPackages.map((name) => `- \`${name}\``).join('\n')}

Type declarations and the TypeScript compiler are excluded wherever they appear:

${typePackages.map((name) => `- \`${name}\``).join('\n')}

Vendored components are discovered from:

${vendorRoots.map((root) => `- \`${root}/*/UPSTREAM.md\``).join('\n')}

Bundled font notices are discovered from:

${fontNoticePaths.map((path) => `- \`${path}\``).join('\n')}

## License Summary

| License | Packages |
| --- | ---: |
${summaryRows.join('\n')}

## Packages

| Package | Versions | License | Homepage |
| --- | --- | --- | --- |
${packageRows.join('\n')}
`;
}

function licenseCounts(entries) {
  return entries.reduce((counts, item) => {
    counts.set(item.license, (counts.get(item.license) || 0) + 1);
    return counts;
  }, new Map());
}

function compareEntries(left, right) {
  return (
    left.name.localeCompare(right.name) ||
    left.license.localeCompare(right.license) ||
    left.versions.localeCompare(right.versions)
  );
}

function normalizeVersions(versions) {
  return Array.isArray(versions) ? versions.join(', ') : String(versions || '');
}

function homepageCell(homepage) {
  return homepage ? `[link](${homepage})` : '';
}

function normalizeFontLicense(license) {
  if (license === 'SIL Open Font License 1.1') return 'OFL-1.1';
  return license;
}

function field(markdown, name) {
  return markdown.match(new RegExp(`^(?:-\\s*)?${name}:\\s*(.+)$`, 'm'))?.[1].trim() || '';
}
