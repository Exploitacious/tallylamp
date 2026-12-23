// Checks the tokens: every pair of text and ground we use keeps its contrast in every theme, and no component
// carries a raw color or a pixel font size. Fails the lint step.
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const css = readFileSync(join(root, 'src/styles/tokens.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

function block(selector) {
  const at = css.indexOf(`${selector} {`);
  if (at < 0) throw new Error(`tokens.css has no ${selector} block`);
  const body = css.slice(css.indexOf('{', at) + 1, css.indexOf('}', at));
  return Object.fromEntries([...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}
const dark = block(":root,\n[data-theme='dark']");
const themes = {
  evening: dark,
  daylight: { ...dark, ...block("[data-theme='light']") },
  black: { ...dark, ...block("[data-theme='black']") },
};

function luminance(value) {
  const m = /^oklch\(([\d.]+) ([\d.]+) ([\d.]+)\)$/.exec(value);
  if (!m) throw new Error(`cannot read ${value}`);
  const [L, C, h] = [Number(m[1]), Number(m[2]), (Number(m[3]) * Math.PI) / 180];
  const [a, b] = [C * Math.cos(h), C * Math.sin(h)];
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const mm = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const clip = (x) => Math.min(1, Math.max(0, x));
  const r = clip(4.0767416621 * l - 3.3077115913 * mm + 0.2309699292 * s);
  const g = clip(-1.2684380046 * l + 2.6097574011 * mm - 0.3413193965 * s);
  const bl = clip(-0.0041960863 * l - 0.7034186147 * mm + 1.707614701 * s);
  return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
}
const ratio = (x, y) => (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);

const hues = ['general', 'kids', 'docs', 'sport', 'film', 'news', 'music'];
const pairs = [
  ...['glass-0', 'glass-1', 'glass-2', 'glass-3'].map((g) => ['ink-1', g, 7]),
  ['ink-2', 'glass-0', 7],
  ['ink-2', 'glass-1', 6],
  ['ink-2', 'glass-2', 4.5],
  ['ink-2', 'glass-3', 4.5],
  ['ink-3', 'glass-0', 4.5],
  ['ink-3', 'glass-1', 4.5],
  ['ink-3', 'glass-2', 4.5],
  ['on-ink', 'ink-1', 7],
  ['on-ink', 'ink-hover', 7],
  ['lamp', 'glass-0', 3],
  ['lamp', 'glass-1', 3],
  ['lamp', 'glass-2', 3],
  ['on-lamp', 'lamp', 4.5],
  ['warn', 'glass-0', 4.5],
  ['warn', 'glass-1', 4.5],
  ['plate-light-ink', 'plate-light', 7],
  ['plate-dark-ink', 'plate-dark', 7],
  ['over-ink', 'over-solid', 7],
  ['over-ink-2', 'over-solid', 4.5],
  ...hues.flatMap((h) => [
    ['ink-1', `${h}-wash`, 7],
    ['ink-1', `${h}-lit`, 7],
    ['ink-2', `${h}-wash`, 4.5],
    [`${h}-mark`, 'glass-0', 4.5],
    [`${h}-mark`, 'glass-1', 4.5],
    [`${h}-mark`, `${h}-wash`, 3],
  ]),
];

let bad = 0;
for (const [name, t] of Object.entries(themes)) {
  let low = [Infinity, ''];
  for (const [fg, bg, need] of pairs) {
    const have = ratio(luminance(t[`--${fg}`]), luminance(t[`--${bg}`]));
    if (have / need < low[0]) low = [have / need, `${fg} on ${bg} ${have.toFixed(2)} (needs ${need})`];
    if (have < need) {
      bad++;
      console.error(`contrast  ${name}: ${fg} on ${bg} is ${have.toFixed(2)}, needs ${need}`);
    }
  }
  if (process.argv.includes('-v')) console.log(`${name}: closest pair is ${low[1]}`);
}

function* files(dir) {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    if (e.isDirectory()) yield* files(join(dir, e.name));
    else if (e.name.endsWith('.svelte')) yield join(dir, e.name);
  }
}
const rules = [
  [/#[0-9a-f]{3,8}\b(?=\s*[;,)}"'])/i, 'raw color'],
  [/\b(?:rgba?|hsla?|oklch|oklab|lab|lch|color-mix)\(/, 'raw color'],
  [/font(?:-size)?:\s*[^;]*\d(?:px|rem)\b/, 'raw font size'],
];
for (const f of files(join(root, 'src'))) {
  readFileSync(f, 'utf8')
    .split('\n')
    .forEach((line, i) => {
      if (/tokens-ok/.test(line)) return;
      for (const [re, what] of rules) {
        if (re.test(line)) {
          bad++;
          console.error(`${what}  ${relative(root, f)}:${i + 1}: ${line.trim()}`);
        }
      }
    });
}
if (bad) {
  console.error(`${bad} token problems`);
  process.exit(1);
}
console.log(`tokens: ${pairs.length} pairs hold in ${Object.keys(themes).length} themes, components are clean`);
