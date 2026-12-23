// The size budgets of docs/PERFORMANCE.md, on what `npm run build` made. First load is the page and what it asks for before it can show
// Home, which is in there (src/main.ts), and nothing that waits for a press. Fails when a budget is broken; `-v` lists the files.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const gz = (f) => gzipSync(readFileSync(dist + f), { level: 9 }).length;
const assets = readdirSync(`${dist}assets`).map((f) => `assets/${f}`);
const html = readFileSync(`${dist}index.html`, 'utf8');

const code = new Map(assets.filter((f) => f.endsWith('.js')).map((f) => [f, readFileSync(dist + f, 'utf8')]));
/** Static imports only: `import("./x.js")` waits. */
const needs = (f) =>
  [...(code.get(f) ?? '').matchAll(/(?:from|import)\s*"\.\/([\w.-]+\.js)"/g)].map((m) => `assets/${m[1]}`);
function closure(from) {
  const all = new Set();
  const walk = (f) => {
    if (all.has(f)) return;
    all.add(f);
    needs(f).forEach(walk);
  };
  from.forEach(walk);
  return [...all];
}
const entry = [...html.matchAll(/(?:src|href)="\.\/(assets\/[\w.-]+\.js)"/g)].map((m) => m[1]);
if (entry.length === 0) throw new Error('the build has no entry: did npm run build finish?');
const script = [...closure(entry), 'boot.js'];
const styles = [...html.matchAll(/href="\.\/(assets\/[\w.-]+\.css)"/g)].map((m) => m[1]);
const fonts = assets.filter((f) => f.endsWith('.woff2'));
const player = assets.filter((f) => /^assets\/hls-/.test(f));

const KB = 1024;
const budgets = [
  ['first script', script, 75 * KB, gz],
  ['first styles', [...new Set(styles)], 14 * KB, gz],
  ['fonts', fonts, 90 * KB, (f) => statSync(dist + f).size],
  ['player library, on demand', player, 200 * KB, gz],
];
let bad = 0;
for (const [name, files, most, measure] of budgets) {
  const each = files.map((f) => [f, measure(f)]);
  const total = each.reduce((n, [, s]) => n + s, 0);
  const ok = total <= most && files.length > 0;
  if (!ok) bad++;
  console.log(`${ok ? 'ok  ' : 'OVER'} ${name}: ${(total / KB).toFixed(1)} of ${most / KB} KB`);
  if (process.argv.includes('-v') || !ok)
    for (const [f, s] of each.sort((a, b) => b[1] - a[1]))
      console.log(`       ${(s / KB).toFixed(1).padStart(6)}  ${f}`);
}
if (player.some((f) => script.includes(f))) {
  bad++;
  console.log('OVER the player library is part of the first load');
}
process.exit(bad ? 1 : 0);
