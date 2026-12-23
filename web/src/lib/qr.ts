/**
 * QR codes for an address, and nothing more: byte mode, error correction M, versions 1 to 10 (213 bytes). Written here because
 * the one place that needs it is the sign-in screen of a television, and a library would be larger than that screen.
 * ISO/IEC 18004.
 */

// Per version at level M: [error bytes per block, blocks in group 1, data bytes in each, blocks in group 2].
const PLAN = [
  [10, 1, 16, 0],
  [16, 1, 28, 0],
  [26, 1, 44, 0],
  [18, 2, 32, 0],
  [24, 2, 43, 0],
  [16, 4, 27, 0],
  [18, 4, 31, 0],
  [22, 2, 38, 2],
  [22, 3, 36, 2],
  [26, 4, 43, 1],
] as const;
const ALIGN = [[], [18], [22], [26], [30], [34], [22, 38], [24, 42], [26, 46], [28, 50]] as const;

const EXP = new Uint8Array(512);
const LOG = new Uint8Array(256);
for (let i = 0, x = 1; i < 255; i++) {
  EXP[i] = EXP[i + 255] = x;
  LOG[x] = i;
  x = (x << 1) ^ (x & 128 ? 0x11d : 0);
}
const times = (a: number, b: number) => (a && b ? EXP[LOG[a]! + LOG[b]!]! : 0);

/** The remainder of the data divided by the generator of degree n: the bytes that let a damaged code be read. */
function correction(data: Uint8Array, n: number): Uint8Array {
  let gen = [1];
  for (let i = 0; i < n; i++) {
    const next = new Array<number>(gen.length + 1).fill(0);
    gen.forEach((g, k) => {
      next[k]! ^= g;
      next[k + 1]! ^= times(g, EXP[i]!);
    });
    gen = next;
  }
  const rest = new Uint8Array(n);
  for (const byte of data) {
    const lead = byte ^ rest[0]!;
    rest.copyWithin(0, 1);
    rest[n - 1] = 0;
    for (let i = 0; i < n; i++) rest[i]! ^= times(gen[i + 1]!, lead);
  }
  return rest;
}

/** Data and correction bytes in the order they are drawn. */
function codewords(text: string): { version: number; bytes: number[] } {
  const raw = new TextEncoder().encode(text);
  const version = PLAN.findIndex(([, a, len, b], i) => raw.length <= a * len + b * (len + 1) - (i < 9 ? 2 : 3)) + 1;
  if (version === 0) throw new RangeError(`too long for a QR code: ${raw.length} bytes`);
  const [ec, a, len, b] = PLAN[version - 1]!;
  const room = a * len + b * (len + 1);
  const bits: number[] = [];
  const put = (value: number, n: number) => {
    for (let i = n - 1; i >= 0; i--) bits.push((value >> i) & 1);
  };
  put(0b0100, 4);
  put(raw.length, version < 10 ? 8 : 16);
  raw.forEach((x) => put(x, 8));
  put(0, Math.min(4, room * 8 - bits.length));
  while (bits.length % 8) bits.push(0);
  const data = new Uint8Array(room);
  for (let i = 0; i < bits.length; i++) data[i >> 3]! |= bits[i]! << (7 - (i & 7));
  for (let i = bits.length / 8, pad = 0xec; i < room; i++, pad ^= 0xec ^ 0x11) data[i] = pad;

  const blocks: Uint8Array[] = [];
  for (let i = 0, at = 0; i < a + b; i++) {
    const n = i < a ? len : len + 1;
    blocks.push(data.subarray(at, (at += n)));
  }
  const checks = blocks.map((x) => correction(x, ec));
  const bytes: number[] = [];
  for (let i = 0; i <= len; i++) for (const x of blocks) if (i < x.length) bytes.push(x[i]!);
  for (let i = 0; i < ec; i++) for (const x of checks) bytes.push(x[i]!);
  return { version, bytes };
}

const MASKS: ((x: number, y: number) => boolean)[] = [
  (x, y) => (x + y) % 2 === 0,
  (_x, y) => y % 2 === 0,
  (x) => x % 3 === 0,
  (x, y) => (x + y) % 3 === 0,
  (x, y) => (Math.floor(y / 2) + Math.floor(x / 3)) % 2 === 0,
  (x, y) => ((x * y) % 2) + ((x * y) % 3) === 0,
  (x, y) => (((x * y) % 2) + ((x * y) % 3)) % 2 === 0,
  (x, y) => (((x + y) % 2) + ((x * y) % 3)) % 2 === 0,
];
const bch = (value: number, poly: number, n: number) => {
  let v = value << n;
  const top = 32 - Math.clz32(poly);
  while (32 - Math.clz32(v) >= top) v ^= poly << (32 - Math.clz32(v) - top);
  return (value << n) | v;
};

/** How hard a pattern is to read: long runs, blocks, shapes like a finder, and too much of one color. */
function penalty(m: boolean[][]): number {
  const n = m.length;
  let bad = 0;
  let dark = 0;
  const FINDER = [true, false, true, true, true, false, true, false, false, false, false];
  const line = (at: (i: number) => boolean) => {
    for (let i = 0, run = 0, was: boolean | undefined; i < n; i++) {
      const v = at(i);
      run = v === was ? run + 1 : 1;
      was = v;
      if (run === 5) bad += 3;
      else if (run > 5) bad++;
      if (i + 11 <= n && (FINDER.every((f, k) => at(i + k) === f) || FINDER.every((f, k) => at(i + 10 - k) === f)))
        bad += 40;
    }
  };
  for (let k = 0; k < n; k++) {
    line((i) => m[k]![i]!);
    line((i) => m[i]![k]!);
    for (let i = 0; i < n; i++) {
      if (m[k]![i]) dark++;
      if (k && i && m[k]![i] === m[k - 1]![i] && m[k]![i] === m[k]![i - 1] && m[k]![i] === m[k - 1]![i - 1]) bad += 3;
    }
  }
  return bad + Math.floor(Math.abs((dark * 100) / (n * n) - 50) / 5) * 10;
}

/** The code as rows of dark and light squares, without the quiet edge a scanner needs around it. */
export function qr(text: string): boolean[][] {
  const { version, bytes } = codewords(text);
  const n = version * 4 + 17;
  const grid: boolean[][] = Array.from({ length: n }, () => new Array<boolean>(n).fill(false));
  const fixed: boolean[][] = Array.from({ length: n }, () => new Array<boolean>(n).fill(false));
  const set = (x: number, y: number, on: boolean) => {
    if (x < 0 || y < 0 || x >= n || y >= n) return;
    grid[y]![x] = on;
    fixed[y]![x] = true;
  };
  for (let i = 0; i < n; i++) {
    set(6, i, i % 2 === 0);
    set(i, 6, i % 2 === 0);
  }
  const square = (cx: number, cy: number, r: number, on: (d: number) => boolean) => {
    for (let dy = -r; dy <= r; dy++)
      for (let dx = -r; dx <= r; dx++) set(cx + dx, cy + dy, on(Math.max(Math.abs(dx), Math.abs(dy))));
  };
  for (const [x, y] of [
    [3, 3],
    [n - 4, 3],
    [3, n - 4],
  ] as const)
    square(x, y, 4, (d) => d !== 2 && d !== 4);
  const at = version > 1 ? [6, ...ALIGN[version - 1]!] : [];
  const last = at.length - 1;
  at.forEach((x, i) =>
    at.forEach((y, k) => {
      if ((i === 0 && k === 0) || (i === 0 && k === last) || (i === last && k === 0)) return;
      square(x, y, 2, (d) => d !== 1);
    }),
  );
  const format = (mask: number) => {
    const bits = bch(mask, 0b10100110111, 10) ^ 0b101010000010010; // level M is 00
    const bit = (i: number) => ((bits >> i) & 1) === 1;
    for (let i = 0; i < 15; i++) {
      if (i < 6) set(8, i, bit(i));
      else if (i < 8) set(8, i + 1, bit(i));
      else set(8, n - 15 + i, bit(i));
      if (i < 8) set(n - 1 - i, 8, bit(i));
      else if (i === 8) set(7, 8, bit(i));
      else set(14 - i, 8, bit(i));
    }
    set(8, n - 8, true);
  };
  format(0); // keeps the squares free
  if (version >= 7) {
    const bits = bch(version, 0b1111100100101, 12);
    for (let i = 0; i < 18; i++) {
      const on = ((bits >> i) & 1) === 1;
      set(n - 11 + (i % 3), Math.floor(i / 3), on);
      set(Math.floor(i / 3), n - 11 + (i % 3), on);
    }
  }

  // Two columns at a time from the right, up and down again, around everything that is fixed.
  let i = 0;
  for (let right = n - 1; right > 0; right -= 2) {
    if (right === 6) right = 5;
    const up = ((right + 1) & 2) === 0;
    for (let k = 0; k < n; k++)
      for (const x of [right, right - 1]) {
        const y = up ? n - 1 - k : k;
        if (fixed[y]![x]) continue;
        grid[y]![x] = i < bytes.length * 8 && ((bytes[i >> 3]! >> (7 - (i & 7))) & 1) === 1;
        i++;
      }
  }

  const flip = (mask: number) => {
    for (let y = 0; y < n; y++)
      for (let x = 0; x < n; x++) if (!fixed[y]![x] && MASKS[mask]!(x, y)) grid[y]![x] = !grid[y]![x];
  };
  let best = 0;
  let least = Infinity;
  for (let mask = 0; mask < 8; mask++) {
    flip(mask);
    format(mask);
    const p = penalty(grid);
    if (p < least) [best, least] = [mask, p];
    flip(mask);
  }
  flip(best);
  format(best);
  return grid;
}

/** The dark squares as one SVG path in units of a square, drawn in rows so a renderer leaves no seams. */
export function qrPath(text: string): { path: string; size: number } {
  const m = qr(text);
  let path = '';
  m.forEach((row, y) => {
    for (let x = 0; x < row.length; x++) {
      if (!row[x]) continue;
      let w = 1;
      while (row[x + w]) w++;
      path += `M${x} ${y}h${w}v1h-${w}z`;
      x += w;
    }
  });
  return { path, size: m.length };
}
