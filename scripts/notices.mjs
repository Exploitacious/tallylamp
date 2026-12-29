// Writes THIRD_PARTY_NOTICES.md from what really ends up in a build: the Go modules linked into the server, the npm
// packages whose code is in the built web app, and the fonts. Run it with `make notices` after changing dependencies.
// It stops when it meets code whose license it has not been told about.
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const web = path.join(root, 'web');
const read = (...p) => readFileSync(path.join(...p), 'utf8').replace(/\r\n/g, '\n').trimEnd();
const run = (cmd, args, cwd = root) =>
  execFileSync(cmd, args, { cwd, encoding: 'utf8', maxBuffer: 64 << 20, env: { ...process.env, CGO_ENABLED: '0' } });

/** A fence that no line inside can close. */
const block = (text) => {
  const ticks = '`'.repeat(Math.max(3, ...[...text.matchAll(/`{3,}/g)].map((m) => m[0].length + 1)));
  return `${ticks}text\n${text}\n${ticks}`;
};

// License files a module ships, but for a logo we do not use and code we do not link.
const wanted = /^(licen[sc]e|copying|notice|patents)/i;
const unused = /^LICENSE-(LOGO|SQLITE_VEC)$/;
const licenses = (dir, what) => {
  const files = readdirSync(dir).filter((f) => wanted.test(f) && !unused.test(f));
  if (files.length === 0) throw new Error(`${what} has no license file`);
  return files.sort().map((f) => `${f}\n\n${block(read(dir, f))}`);
};

// ---- Go ----

const goroot = run('go', ['env', 'GOROOT']).trim();
const goVersion = run('go', ['env', 'GOVERSION']).trim();
const list = '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}';
const modules = new Set(
  ['amd64', 'arm64'].flatMap((arch) =>
    execFileSync('go', ['list', '-deps', '-f', list, './cmd/tallylamp'], {
      cwd: root,
      encoding: 'utf8',
      env: { ...process.env, CGO_ENABLED: '0', GOOS: 'linux', GOARCH: arch },
    })
      .split('\n')
      .filter(Boolean),
  ),
);
const goParts = [...modules].sort().map((line) => {
  const [name, version, ...dir] = line.split(' ');
  return { name, version, texts: licenses(dir.join(' '), name) };
});
goParts.unshift({ name: 'The Go standard library and runtime', version: goVersion, texts: licenses(goroot, 'Go') });

// ---- the web app ----

/** The npm package a source path belongs to. */
const owner = (source) => {
  const at = source.lastIndexOf('node_modules/');
  if (at < 0) return undefined;
  const [a, b] = source.slice(at + 'node_modules/'.length).split('/');
  return a.startsWith('@') ? `${a}/${b}` : a;
};

const out = mkdtempSync(path.join(os.tmpdir(), 'tallylamp-notices-'));
const inBundle = new Set();
try {
  run(path.join(web, 'node_modules/.bin/vite'), ['build', '--sourcemap', '--outDir', out, '--emptyOutDir'], web);
  for (const f of readdirSync(out, { recursive: true })) {
    if (!f.endsWith('.map')) continue;
    for (const s of JSON.parse(read(out, f)).sources) if (owner(s)) inBundle.add(owner(s));
  }
} finally {
  rmSync(out, { recursive: true, force: true });
}
const pkg = (name) => JSON.parse(read(web, 'node_modules', name, 'package.json'));
const npmParts = [...inBundle].sort().map((name) => ({
  name,
  version: pkg(name).version,
  texts: licenses(path.join(web, 'node_modules', name), name),
}));

// hls.js is published already bundled, with other people's code inside it. Its source map names them; their license
// texts are not installed with it, so they are kept in scripts/licenses.
const inside = {
  eventemitter3: 'eventemitter3.txt',
  'url-toolkit': 'url-toolkit.txt',
  '@svta/cml-cmcd': 'svta-cml.txt',
  '@svta/cml-id3': 'svta-cml.txt',
  '@svta/cml-structured-field-values': 'svta-cml.txt',
  '@svta/cml-utils': 'svta-cml.txt',
};
if (inBundle.has('hls.js')) {
  const map = JSON.parse(read(web, 'node_modules/hls.js/dist/hls.mjs.map'));
  const bundled = [...new Set(map.sources.map(owner).filter(Boolean))];
  const declared = pkg('hls.js').devDependencies;
  const byFile = new Map();
  for (const name of bundled.sort()) {
    const file = inside[name];
    if (!file) throw new Error(`hls.js now carries ${name}: add its license to scripts/licenses`);
    byFile.set(file, [...(byFile.get(file) ?? []), `${name} ${declared[name] ?? ''}`.trim()]);
  }
  for (const [file, names] of byFile) {
    npmParts.push({
      name: `${names.join(', ')} (inside hls.js)`,
      version: '',
      texts: [block(read(root, 'scripts/licenses', file))],
    });
  }
}

// ---- what the image listens and looks with ----

const licensed = (file) => [block(read(root, 'scripts/licenses', file))];
const earParts = [
  { name: 'whisper.cpp and ggml 1.9.6 (hear, which names the language spoken)', texts: licensed('whisper-cpp.txt') },
  // ggml's CPU code carries this notice of its own (ggml/src/ggml-cpu/ops.cpp).
  { name: 'YaRN, the rope scaling inside ggml (jquesnelle/yarn)', texts: licensed('yarn.txt') },
  { name: 'OpenAI Whisper, the weights of the base model (ggml-base-q5_1.bin)', texts: licensed('openai-whisper.txt') },
  { name: 'Tesseract OCR and its English data (the Debian packages)', texts: licensed('tesseract.txt') },
];

// ---- fonts ----

const fontParts = [{ name: 'Archivo (the typeface of the app)', texts: [block(read(web, 'public/fonts/Archivo-OFL.txt'))] }];
const demoFonts = path.join(root, 'cmd/fakepanel/art/fonts');
const demo = readdirSync(demoFonts)
  .filter((f) => /^OFL-.*\.txt$/.test(f))
  .sort()
  .map((f) => ({ name: f.slice(4, -4), texts: [block(read(demoFonts, f))] }));

// ---- the page ----

const section = (title, parts) =>
  [`## ${title}`, ...parts.map((p) => [`### ${p.name}${p.version ? ` ${p.version}` : ''}`, ...p.texts].join('\n\n'))];

const page = [
  '# Third-party notices',
  'Tallylamp includes the work of others. This file is made by `scripts/notices.mjs` from the dependency trees of a build; do not edit it by hand.',
  [
    '| Where | What |',
    '| --- | --- |',
    `| The server | ${goParts.map((p) => p.name).join(', ')} |`,
    `| The web app | ${[...inBundle].sort().join(', ')} |`,
    '| Its typeface | Archivo, SIL Open Font License 1.1 |',
    '| The container image, to listen and look at night | whisper.cpp and ggml (MIT), OpenAI Whisper model weights (MIT), Tesseract (Apache 2.0) |',
    '| The languages films and shows were made in and how long films run (`internal/origin`) | Wikidata, public domain (CC0 1.0), https://www.wikidata.org |',
    '| The demo provider only | Nine display faces for its drawn posters and logos, SIL Open Font License 1.1 |',
  ].join('\n'),
  [
    'The container image also carries Debian packages, among them ffmpeg (built with GPL parts), the VA-API drivers, curl,',
    'tzdata and ca-certificates. Each keeps its license in `/usr/share/doc/<package>/copyright` inside the image, and Debian',
    'publishes their source at https://sources.debian.org. Tallylamp runs ffmpeg as a separate program and does not link it.',
  ].join('\n'),
  ...section('Server', goParts),
  ...section('Web app', npmParts),
  ...section('Listening, in the container image', earParts),
  ...section('Typeface', fontParts),
  ...section('Demo provider (cmd/fakepanel)', demo),
].join('\n\n');

writeFileSync(path.join(root, 'THIRD_PARTY_NOTICES.md'), `${page}\n`);
console.log(`THIRD_PARTY_NOTICES.md: ${goParts.length} in the server, ${npmParts.length} in the web app`);
