// Draws the app icons: a small test card with the lamp lit. Run after changing the drawing; the results are committed.
//   CHROME=/path/to/chrome node scripts/icons.mjs
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';

const out = (name) => fileURLToPath(new URL(`../public/icons/${name}`, import.meta.url));
const GLASS = '#1c2727';
const ROOM = '#121b1b';
const LAMP = '#fd5146';
const BARS = ['#b7c1c1', '#d5be63', '#40d2dc', '#83d296', '#ea9cd6', '#86bfff', '#c2aefc'];

/** The outline of a picture tube: a superellipse. */
function tube(x, y, w, h, n = 4.4) {
  const pts = [];
  for (let i = 0; i < 80; i++) {
    const t = (i / 80) * 2 * Math.PI;
    const p = (v) => Math.sign(v) * Math.abs(v) ** (2 / n);
    pts.push(
      `${(x + w / 2 + (w / 2) * p(Math.cos(t))).toFixed(1)} ${(y + h / 2 + (h / 2) * p(Math.sin(t))).toFixed(1)}`,
    );
  }
  return `M${pts.join('L')}Z`;
}

function card(x, y, w, h) {
  const cx = x + w / 2;
  const cy = y + h / 2;
  const bar = w / 7;
  return `<clipPath id="t"><path d="${tube(x, y, w, h)}"/></clipPath><g clip-path="url(#t)">${BARS.map(
    (c, i) =>
      `<rect x="${(x + i * bar).toFixed(1)}" y="${y}" width="${(bar + 1).toFixed(1)}" height="${h}" fill="${c}"/>`,
  ).join(
    '',
  )}</g><circle cx="${cx}" cy="${cy}" r="${(h * 0.355).toFixed(1)}" fill="${ROOM}"/><circle cx="${cx}" cy="${cy}" r="${(h * 0.215).toFixed(1)}" fill="${LAMP}"/>`;
}
const svg = (inner) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">${inner}</svg>`;
const favicon = svg(card(8, 58, 496, 396));
const plate = svg(`<path d="${tube(0, 0, 512, 512, 5)}" fill="${GLASS}"/>${card(72, 108, 368, 296)}`);
const maskable = svg(`<rect width="512" height="512" fill="${GLASS}"/>${card(100, 131, 312, 250)}`);

writeFileSync(out('favicon.svg'), favicon);
const browser = await chromium.launch({ executablePath: chrome() });
for (const [name, body, size] of [
  ['icon-192.png', plate, 192],
  ['icon-512.png', plate, 512],
  ['maskable-512.png', maskable, 512],
  ['apple-touch-icon.png', maskable, 180],
  ['favicon-32.png', favicon, 32],
]) {
  const page = await browser.newPage({ viewport: { width: size, height: size } });
  await page.setContent(`<style>*{margin:0}svg{display:block;width:${size}px;height:${size}px}</style>${body}`);
  await page.screenshot({ path: out(name), omitBackground: true });
  await page.close();
}
await browser.close();
