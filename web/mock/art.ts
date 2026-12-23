import { readFileSync } from 'node:fs';
import { Rand } from './rand.ts';

/**
 * Pictures for a catalog that does not exist: posters, wide art and channel logos, drawn as SVG from a seed. Nothing here is
 * anyone's artwork. Letters are Archivo outlines (glyphs.json), because an SVG used as an image cannot load a font.
 */
type Face = 'wide' | 'mid' | 'slim';
type Glyphs = Record<Face, Record<string, [number, string]>>;
const GLYPHS = JSON.parse(readFileSync(new URL('./glyphs.json', import.meta.url), 'utf8')) as Glyphs;

const n = (v: number) => Math.round(v * 10) / 10;

function measure(s: string, face: Face, size: number, track = 0): number {
  let x = 0;
  for (const ch of s) x += ((GLYPHS[face][ch] ?? GLYPHS[face]['-']!)[0] * size) / 100 + track;
  return x - track;
}
/** One line of outlines. */
function line(
  s: string,
  face: Face,
  size: number,
  x: number,
  y: number,
  fill: string,
  anchor: 'start' | 'middle' | 'end' = 'start',
  track = 0,
): string {
  const w = measure(s, face, size, track);
  let at = anchor === 'start' ? x : anchor === 'middle' ? x - w / 2 : x - w;
  let out = '';
  for (const ch of s) {
    const g = GLYPHS[face][ch] ?? GLYPHS[face]['-']!;
    if (g[1]) out += `<path transform="translate(${n(at)} ${n(y)}) scale(${size / 100})" d="${g[1]}"/>`;
    at += (g[0] * size) / 100 + track;
  }
  return `<g fill="${fill}">${out}</g>`;
}
/** Breaks a title into the fewest lines that let it be set large. */
function set(
  title: string,
  face: Face,
  width: number,
  height: number,
  most: number,
): { lines: string[]; size: number } {
  const words = title.split(' ');
  let best = { lines: [title], size: 0 };
  for (let k = 1; k <= Math.min(words.length, 4); k++) {
    const target = title.length / k;
    const lines: string[] = [];
    let cur = '';
    for (const w of words) {
      if (cur && lines.length < k - 1 && (cur + ' ' + w).length > target + 2) {
        lines.push(cur);
        cur = w;
      } else cur = cur ? `${cur} ${w}` : w;
    }
    lines.push(cur);
    const widest = Math.max(...lines.map((l) => measure(l, face, 100)));
    const size = Math.min(most, (width / widest) * 100, height / (lines.length * 0.98));
    if (size > best.size * 1.04) best = { lines, size };
  }
  return best;
}

/** Ground, two masses, a light, and the ink the title is set in. */
const PALETTES: [string, string, string, string, string][] = [
  ['#e8dcc4', '#c8553d', '#2d3a3a', '#f2b134', '#22282a'],
  ['#16302b', '#694873', '#8b728e', '#f0e7d8', '#f0e7d8'],
  ['#f2e8cf', '#386641', '#6a994e', '#bc4749', '#23351f'],
  ['#0d1b2a', '#1b3a4b', '#415a77', '#e0a458', '#f1ece2'],
  ['#2b2d42', '#8d99ae', '#d6563c', '#edf2f4', '#edf2f4'],
  ['#dfe0d4', '#5b7553', '#8eb897', '#25283d', '#25283d'],
  ['#3d1f2b', '#8f2d56', '#d81159', '#ffbc42', '#fff1dc'],
  ['#cfd8d7', '#3b5b66', '#80a1a6', '#e4572e', '#1d2c31'],
  ['#101418', '#3a4a52', '#7d8f93', '#d9e5e2', '#e9efed'],
  ['#f6d8ae', '#2e4057', '#da4167', '#f4d35e', '#22314a'],
  ['#1f1a17', '#5c4742', '#a5907e', '#f7ecd8', '#f7ecd8'],
  ['#c5dbe0', '#17252a', '#2b7a78', '#fefcf3', '#17252a'],
  ['#43281c', '#a7754d', '#d9ae6d', '#f3e3c3', '#f7ead0'],
  ['#e9e3d5', '#1c2321', '#7d98a1', '#a9b4c2', '#1c2321'],
  ['#0b2027', '#1f5c66', '#40798c', '#f6f1d1', '#f6f1d1'],
  ['#efc7a2', '#7a306c', '#8e8dbe', '#f7f0f5', '#3e1838'],
  ['#d9d2c5', '#8c2f39', '#461220', '#fcb9b2', '#33101a'],
  ['#19323c', '#a93f55', '#f3f7f0', '#8c5e58', '#f3f7f0'],
  ['#f4f1de', '#3d405b', '#81b29a', '#e07a5f', '#2d3049'],
  ['#222e24', '#4f6d4a', '#93a87e', '#efe6c0', '#efe6c0'],
];

type Scene = (r: Rand, w: number, h: number, c: readonly [string, string, string, string, string]) => string;

const hills = (r: Rand, w: number, y: number, amp: number, fill: string, h: number) => {
  const k = r.float(1.2, 2.6);
  const p = r.float(0, 6);
  let d = `M0 ${h}L0 ${n(y)}`;
  for (let i = 0; i <= 24; i++) {
    const x = (i / 24) * w;
    d += `L${n(x)} ${n(y + Math.sin((i / 24) * Math.PI * k + p) * amp + Math.sin((i / 24) * Math.PI * k * 2.7 + p * 2) * amp * 0.35)}`;
  }
  return `<path d="${d}L${w} ${h}Z" fill="${fill}"/>`;
};

const SCENES: Scene[] = [
  // a low sun over folded land
  (r, w, h, c) => {
    const x = r.float(0.25, 0.75) * w;
    return `<circle cx="${n(x)}" cy="${n(h * r.float(0.36, 0.5))}" r="${n(Math.min(w, h) * r.float(0.2, 0.3))}" fill="${c[3]}"/>${hills(r, w, h * 0.58, h * 0.05, c[2], h)}${hills(r, w, h * 0.7, h * 0.06, c[1], h)}${hills(r, w, h * 0.86, h * 0.03, mix(c[1], c[0], 0.5), h)}`;
  },
  // windows at night
  (r, w, h, c) => {
    let out = '';
    const cols = Math.round(w / 34);
    for (let i = 0; i < cols; i++) {
      const bh = r.float(0.3, 0.72) * h;
      const bw = w / cols;
      out += `<rect x="${n(i * bw)}" y="${n(h - bh)}" width="${n(bw + 0.6)}" height="${n(bh)}" fill="${i % 2 ? c[1] : c[2]}"/>`;
      for (let y = h - bh + 12; y < h - 14; y += 15)
        for (let k = 0; k < 3; k++)
          if (r.chance(0.22))
            out += `<rect x="${n(i * bw + 5 + k * (bw / 3.4))}" y="${n(y)}" width="5" height="7" fill="${c[3]}"/>`;
    }
    return out;
  },
  // one large ring, cut by the edge
  (r, w, h, c) => {
    const R = Math.max(w, h) * r.float(0.34, 0.5);
    const x = r.chance(0.5) ? w * 0.92 : w * 0.1;
    const y = h * r.float(0.4, 0.62);
    return `<circle cx="${n(x)}" cy="${n(y)}" r="${n(R)}" fill="none" stroke="${c[1]}" stroke-width="${n(R * 0.42)}"/><circle cx="${n(x)}" cy="${n(y)}" r="${n(R * 0.42)}" fill="${c[3]}"/>`;
  },
  // a road to the horizon
  (r, w, h, c) => {
    const y = h * r.float(0.42, 0.55);
    const x = w * r.float(0.35, 0.65);
    return `<rect y="${n(y)}" width="${w}" height="${n(h - y)}" fill="${c[1]}"/><circle cx="${n(x)}" cy="${n(y)}" r="${n(w * 0.14)}" fill="${c[3]}"/><rect y="${n(y)}" width="${w}" height="${n(h - y)}" fill="${c[1]}"/><path d="M${n(x - 2)} ${n(y)}L${n(w * 0.1)} ${h}H${n(w * 0.9)}L${n(x + 2)} ${n(y)}Z" fill="${c[2]}"/>${[0.08, 0.2, 0.38, 0.62].map((t, i) => `<rect x="${n(x + (w / 2 - x) * t - (1 + i * 1.6))}" y="${n(y + (h - y) * t)}" width="${2 + i * 3.2}" height="${n((h - y) * (0.05 + i * 0.03))}" fill="${c[3]}"/>`).join('')}`;
  },
  // standing slabs
  (r, w, h, c) => {
    let out = '';
    const k = r.int(4, 7);
    for (let i = 0; i < k; i++) {
      const x = (i / k) * w * 1.05;
      const y = h * r.float(0.2, 0.62);
      out += `<path d="M${n(x)} ${h}V${n(y)}l${n(w / k)} ${n(-h * 0.06)}V${h}Z" fill="${[c[1], c[2], c[3]][i % 3]}"/>`;
    }
    return out;
  },
  // sea and a small boat
  (r, w, h, c) => {
    let out = `<circle cx="${n(w * r.float(0.3, 0.7))}" cy="${n(h * 0.34)}" r="${n(Math.min(w, h) * 0.15)}" fill="${c[3]}"/>`;
    for (let i = 0; i < 9; i++) {
      const y = h * (0.52 + i * 0.056);
      out += `<path d="M0 ${n(y)}${Array.from({ length: 6 }, (_, k) => `q${n(w / 12)} ${k % 2 ? 7 : -7} ${n(w / 6)} 0`).join('')}V${h}H0Z" fill="${i % 2 ? c[2] : c[1]}"/>`;
    }
    const bx = w * r.float(0.35, 0.65);
    const by = h * 0.55;
    return `${out}<path d="M${n(bx - 24)} ${n(by)}h48l-9 13h-30zM${n(bx - 1)} ${n(by - 4)}v-46l22 40z" fill="${c[4]}"/>`;
  },
  // stairs
  (r, w, h, c) => {
    const k = 7;
    let out = `<rect x="${n(w * 0.56)}" y="${n(h * 0.12)}" width="${n(w * 0.26)}" height="${n(h * 0.24)}" fill="${c[3]}"/>`;
    for (let i = 0; i < k; i++)
      out += `<rect x="${n((i * w) / k)}" y="${n(h * (0.86 - i * 0.075))}" width="${w}" height="${h}" fill="${i % 2 ? c[1] : c[2]}"/>`;
    return r.chance(0.5) ? out : `<g transform="translate(${w} 0) scale(-1 1)">${out}</g>`;
  },
  // two faces of one circle
  (r, w, h, c) => {
    const R = Math.min(w, h) * 0.36;
    const y = h * 0.5;
    const gap = r.float(8, 26);
    return `<path d="M${n(w / 2 - gap)} ${n(y - R)}a${n(R)} ${n(R)} 0 0 0 0 ${n(2 * R)}z" fill="${c[1]}"/><path d="M${n(w / 2 + gap)} ${n(y - R + gap)}a${n(R)} ${n(R)} 0 0 1 0 ${n(2 * R)}z" fill="${c[3]}"/>`;
  },
  // rain, or a curtain
  (r, w, h, c) => {
    let out = `<rect y="${n(h * 0.74)}" width="${w}" height="${n(h * 0.3)}" fill="${c[1]}"/>`;
    for (let x = -h * 0.2; x < w; x += r.float(12, 24))
      out += `<path d="M${n(x)} ${n(h * r.float(0, 0.5))}l${n(h * 0.09)} ${n(h * 0.34)}" stroke="${r.chance(0.18) ? c[3] : c[2]}" stroke-width="${n(r.float(2, 5))}"/>`;
    return `${out}<path d="M${n(w * 0.5 - 13)} ${n(h * 0.76)}v-62q0-15 13-15t13 15v62z" fill="${c[4]}"/><circle cx="${n(w * 0.5)}" cy="${n(h * 0.76 - 90)}" r="11" fill="${c[4]}"/>`;
  },
  // leaves
  (r, w, h, c) => {
    let out = '';
    for (let i = 0; i < 11; i++) {
      const s = r.float(0.5, 1.2) * Math.min(w, h) * 0.3;
      out += `<path transform="translate(${n(r.float(0, 1) * w)} ${n(r.float(0.25, 1) * h)}) rotate(${r.int(0, 360)})" d="M0 ${n(-s)}Q${n(s * 0.52)} 0 0 ${n(s)}Q${n(-s * 0.52)} 0 0 ${n(-s)}Z" fill="${[c[1], c[2], c[1], c[3]][i % 4]}"/>`;
    }
    return out;
  },
  // a lit door
  (r, w, h, c) => {
    const x = w * r.float(0.3, 0.6);
    const dw = w * 0.2;
    const y = h * 0.4;
    const f = h * 0.76;
    return `<rect y="${n(f)}" width="${w}" height="${h}" fill="${c[1]}"/><rect x="${n(x)}" y="${n(y)}" width="${n(dw)}" height="${n(f - y)}" fill="${c[3]}"/><path d="M${n(x)} ${n(f)}h${n(dw)}l${n(w * 0.26)} ${n(h * 0.26)}h${n(-dw * 2.1)}z" fill="${mix(c[3], c[1], 0.45)}"/><path d="M${n(x + dw * 0.36)} ${n(f)}v-46q0-11 9-11t9 11v46z" fill="${c[4]}"/><circle cx="${n(x + dw * 0.36 + 9)}" cy="${n(f - 68)}" r="8" fill="${c[4]}"/>`;
  },
  // contour lines
  (r, w, h, c) => {
    let out = '';
    const x = w * r.float(0.3, 0.7);
    const y = h * r.float(0.4, 0.6);
    for (let i = 11; i > 0; i--)
      out += `<ellipse cx="${n(x + i * 5)}" cy="${n(y - i * 3)}" rx="${n(i * w * 0.075)}" ry="${n(i * h * 0.05)}" fill="${i % 3 === 0 ? c[1] : i % 3 === 1 ? c[2] : c[0]}" transform="rotate(${r.int(-9, 9)} ${n(x)} ${n(y)})"/>`;
    return `${out}<circle cx="${n(x + 5)}" cy="${n(y - 3)}" r="${n(w * 0.03)}" fill="${c[3]}"/>`;
  },
];

function rgb(hex: string): [number, number, number] {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as [number, number, number];
}
function mix(a: string, b: string, t: number): string {
  const [x, y] = [rgb(a), rgb(b)];
  return `#${x
    .map((v, i) =>
      Math.round(v * (1 - t) + y[i]! * t)
        .toString(16)
        .padStart(2, '0'),
    )
    .join('')}`;
}

function design(seed: string) {
  const r = new Rand(`art:${seed}`);
  const p = r.pick(PALETTES);
  return {
    r,
    p,
    scene: r.pick(SCENES),
    face: r.pick(['wide', 'wide', 'mid', 'slim', 'slim'] as Face[]),
    top: r.chance(0.55),
    upper: r.chance(0.5),
  };
}

/** The color a poster is remembered by, for the space before it arrives. */
export function tone(seed: string): string {
  const { p } = design(seed);
  return mix(p[0], p[1], 0.35);
}

export function poster(seed: string, title: string, by: string): string {
  const [w, h] = [400, 600];
  const { r, p, scene, face, top, upper } = design(seed);
  const words = upper ? title.toUpperCase() : title;
  const room = face === 'slim' ? 190 : 140;
  const { lines, size } = set(words, face, 340, room, face === 'slim' ? 128 : 74);
  const step = size * (upper ? 0.88 : 0.98);
  const block = lines.length * step;
  const y0 = top ? 34 + size * 0.74 : h - 58 - block + step * 0.86;
  const middle = face !== 'slim' && r.chance(0.35);
  const text = lines
    .map((l, i) =>
      line(
        l,
        face,
        size,
        middle ? w / 2 : 30,
        y0 + i * step,
        p[4],
        middle ? 'middle' : 'start',
        upper && face === 'wide' ? 0.5 : -size * 0.012,
      ),
    )
    .join('');
  // Letters over a busy part get the ground color behind them.
  const shade = top
    ? `<rect width="${w}" height="${n(y0 + block - step * 0.5 + 26)}" fill="${p[0]}"/>`
    : `<rect y="${n(h - block - 92)}" width="${w}" height="${n(block + 93)}" fill="${p[0]}"/>`;
  const credit = line(
    by,
    'mid',
    13,
    middle ? w / 2 : 31,
    top ? y0 + block - step * 0.5 + 12 : h - 26,
    p[4],
    middle ? 'middle' : 'start',
    0.3,
  );
  return svg(w, h, `<rect width="${w}" height="${h}" fill="${p[0]}"/>${scene(r, w, h, p)}${shade}${text}${credit}`);
}

export function wide(seed: string, shift = 0): string {
  const [w, h] = [960, 540];
  const { r, p, scene } = design(seed);
  for (let i = 0; i < shift; i++) r.next();
  const s = shift ? SCENES[(SCENES.indexOf(scene) + shift) % SCENES.length]! : scene;
  return svg(w, h, `<rect width="${w}" height="${h}" fill="${p[0]}"/>${s(r, w, h, p)}`);
}

const svg = (w: number, h: number, inner: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" overflow="hidden">${inner}</svg>`;

export interface Logo {
  text: string;
  small?: string;
  /** light letters on nothing, dark letters on nothing, or a block of color behind them. */
  kind: 'light' | 'dark' | 'block';
  color: string;
  mark: 'none' | 'bar' | 'disc' | 'ring' | 'square' | 'slash' | 'wave' | 'peak';
  face: Face;
}

/** A channel logo, drawn tight to its edges like the ones a provider sends. */
export function logo(l: Logo): string {
  const ink = l.kind === 'dark' ? '#14181a' : '#ffffff';
  const size = 64;
  const tw = measure(l.text, l.face, size, -1);
  const sw = l.small ? measure(l.small, 'mid', 20, 1.5) : 0;
  const m = { none: 0, bar: 18, disc: 58, ring: 58, square: 58, slash: 34, wave: 62, peak: 60 }[l.mark];
  const gap = m ? 14 : 0;
  const pad = l.kind === 'block' ? 24 : 2;
  const w = m + gap + Math.max(tw, sw) + pad * 2;
  const h = (l.small ? 86 : 60) + pad * 2;
  const y = pad + 54;
  const c = l.kind === 'block' ? ink : l.color;
  const mid = pad + 30;
  const marks: Record<Logo['mark'], string> = {
    none: '',
    bar: `<rect x="${pad}" y="${pad + 6}" width="16" height="50" fill="${c}"/>`,
    disc: `<circle cx="${pad + 28}" cy="${mid}" r="27" fill="${c}"/>`,
    ring: `<circle cx="${pad + 28}" cy="${mid}" r="21" fill="none" stroke="${c}" stroke-width="12"/>`,
    square: `<rect x="${pad}" y="${pad + 3}" width="54" height="54" fill="${c}"/><path d="M${pad + 12} ${pad + 45}L${pad + 27} ${pad + 14}l15 31z" fill="${l.kind === 'block' ? l.color : ink}"/>`,
    slash: `<path d="M${pad} ${pad + 57}l16-54h16l-16 54z" fill="${c}"/>`,
    wave: `<path d="M${pad} ${mid}q14-30 29 0t29 0" fill="none" stroke="${c}" stroke-width="12"/>`,
    peak: `<path d="M${pad} ${pad + 57}l20-38 11 18 9-14 18 34z" fill="${c}"/>`,
  };
  return svg(
    Math.ceil(w),
    h,
    `${l.kind === 'block' ? `<rect width="${Math.ceil(w)}" height="${h}" rx="8" fill="${l.color}"/>` : ''}${marks[l.mark]}${line(l.text, l.face, size, pad + m + gap, y, ink, 'start', -1)}${l.small ? line(l.small, 'mid', 20, pad + m + gap + 2, y + 26, ink, 'start', 1.5) : ''}`,
  );
}
