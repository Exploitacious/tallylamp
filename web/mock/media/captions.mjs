// Writes captions into the picture of the night loop, the way American television carries them (CEA-608 inside H.264), so the
// player's live captions have something to read. Run it after make.mjs; the results are committed.
//   node mock/media/captions.mjs
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const dir = `${fileURLToPath(new URL('.', import.meta.url))}night`;
const LINES = [
  [1, 'You are listening to the', 'coast. It is a clear night.'],
  [7, 'One ship is out there,', 'and she knows the way.'],
  [13, '[waves]', ''],
  [19, 'We will leave the light on', 'for her.'],
];
const HOLD = 4.5;

/** Bytes travel with odd parity. */
const odd = (b) => {
  let n = 0;
  for (let i = 0; i < 7; i++) n += (b >> i) & 1;
  return n % 2 ? b : b | 0x80;
};
const command = (code) => [
  [0x14, code],
  [0x14, code],
];
const words = (text) => {
  const out = [];
  for (let i = 0; i < text.length; i += 2)
    out.push([text.charCodeAt(i), i + 1 < text.length ? text.charCodeAt(i + 1) : 0]);
  return out;
};
const show = (one, two) => [
  ...command(0x20), // loading, not shown yet
  ...command(0x2e),
  ...command(two ? 0x40 : 0x60), // the line above the last, or the last
  ...words(one),
  ...(two ? [...command(0x60), ...words(two)] : []),
  ...command(0x2f), // now
];
/** An SEI message with caption pairs, 31 at most in one. */
const sei = (pairs) => {
  const data = [0xb5, 0x00, 0x31, 0x47, 0x41, 0x39, 0x34, 0x03, 0x40 | pairs.length, 0xff];
  for (const [a, b] of pairs) data.push(0xfc, odd(a), odd(b));
  data.push(0xff);
  const raw = [0x06, 0x04, data.length, ...data, 0x80];
  const out = [0, 0, 0, 1];
  let zeros = 0;
  for (const b of raw) {
    if (zeros >= 2 && b <= 3) {
      out.push(3);
      zeros = 0;
    }
    out.push(b);
    zeros = b === 0 ? zeros + 1 : 0;
  }
  return Buffer.from(out);
};

let zero;
const due = LINES.flatMap(([at, one, two]) => [
  { at, pairs: show(one, two) },
  { at: at + HOLD, pairs: command(0x2c) },
]);
/** What to put into the picture shown at a moment of the loop. */
const take = (t) => {
  const out = [];
  while (due.length && due[0].at <= t) {
    const { pairs } = due.shift();
    for (let i = 0; i < pairs.length; i += 28) out.push(sei(pairs.slice(i, i + 28)));
  }
  return out;
};

for (const file of readdirSync(dir).sort()) {
  const ts = readFileSync(`${dir}/${file}`);
  const packets = [];
  let video;
  let pes; // the picture being put together: its packets' heads and its bytes
  let cc;
  const flush = () => {
    if (!pes) return;
    const all = Buffer.concat(pes.body);
    const head = 9 + all[8];
    const flags = all[7] >> 6;
    const pts = flags
      ? ((all[9] >> 1) & 7) * 2 ** 30 + ((all[10] << 7) | (all[11] >> 1)) * 2 ** 15 + ((all[12] << 7) | (all[13] >> 1))
      : 0;
    zero ??= pts;
    const extra = take((pts - zero) / 90000);
    // After the delimiter that every picture starts with.
    const from = all.indexOf(Buffer.from([0, 0, 1]), head + 4);
    const cut = from > 0 && all[from - 1] === 0 ? from - 1 : from;
    const body = extra.length ? Buffer.concat([all.subarray(0, cut), ...extra, all.subarray(cut)]) : all;
    if (body.length !== all.length) body.writeUInt16BE(0, 4); // no length: allowed for pictures
    let at = 0;
    let first = true;
    while (at < body.length) {
      const adapt = first ? pes.adapt : Buffer.alloc(0);
      const room = 184 - adapt.length;
      const left = body.length - at;
      const p = Buffer.alloc(188, 0xff);
      p[0] = 0x47;
      p.writeUInt16BE((first ? 0x4000 : 0) | video, 1);
      cc = (cc + 1) & 15;
      if (left >= room) {
        p[3] = (adapt.length ? 0x30 : 0x10) | cc;
        adapt.copy(p, 4);
        body.copy(p, 4 + adapt.length, at, at + room);
        at += room;
      } else {
        // The last one is filled up in front of what it carries.
        p[3] = 0x30 | cc;
        p[4] = 183 - left;
        if (adapt.length) adapt.subarray(1).copy(p, 5);
        else if (p[4] > 0) p[5] = 0;
        body.copy(p, 188 - left, at);
        at = body.length;
      }
      packets.push(p);
      first = false;
    }
    pes = undefined;
  };
  for (let o = 0; o + 188 <= ts.length; o += 188) {
    const p = ts.subarray(o, o + 188);
    const pid = p.readUInt16BE(1) & 0x1fff;
    const start = (p[1] & 0x40) !== 0;
    const has = (p[3] >> 4) & 3;
    const adapt = has & 2 ? p.subarray(4, 5 + p[4]) : Buffer.alloc(0);
    const load = has & 1 ? p.subarray(4 + adapt.length) : Buffer.alloc(0);
    if (video === undefined && start && load.length > 4 && load.readUInt32BE(0) === 0x000001e0) video = pid;
    if (pid !== video) {
      // Other streams keep their place between pictures.
      if (pes) pes.after.push(p);
      else packets.push(p);
      continue;
    }
    if (start) {
      const after = pes?.after ?? [];
      cc ??= ((p[3] & 15) + 15) & 15;
      flush();
      packets.push(...after);
      // Filling in the first packet belongs to its old length; the clock and the flags stay.
      const flags = adapt.length > 1 ? adapt[1] : 0;
      const keep =
        adapt.length > 1
          ? Buffer.concat([Buffer.from([flags & 0x10 ? 7 : 1]), adapt.subarray(1, flags & 0x10 ? 8 : 2)])
          : adapt.subarray(0, 0);
      pes = { adapt: keep, body: [load], after: [] };
    } else pes?.body.push(load);
  }
  const after = pes?.after ?? [];
  flush();
  packets.push(...after);
  writeFileSync(`${dir}/${file}`, Buffer.concat(packets));
}
console.log('captions written,', due.length, 'left over');
