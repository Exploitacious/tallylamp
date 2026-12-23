// Draws and encodes the pictures the mock plays: a night coast that loops every 24 seconds, in three lights. The results are
// committed, so nobody needs ffmpeg to run the mock.
//   node mock/media/make.mjs
import { spawn } from 'node:child_process';
import { mkdirSync, readdirSync, rmSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
const font = process.env.FONT ?? `${here}../../../web/src/assets/archivo.woff2`;
const [W, H, FPS, SECS] = [640, 360, 24, 24];
const LIGHTS = {
  dusk: {
    sky: [
      [22, 36, 52],
      [196, 112, 92],
    ],
    far: [66, 70, 92],
    mid: [38, 52, 66],
    near: [14, 24, 28],
    sun: [255, 214, 160],
  },
  night: {
    sky: [
      [10, 18, 26],
      [42, 74, 86],
    ],
    far: [30, 56, 66],
    mid: [20, 40, 48],
    near: [8, 16, 20],
    sun: [230, 238, 232],
  },
  dawn: {
    sky: [
      [92, 126, 142],
      [240, 206, 170],
    ],
    far: [122, 142, 146],
    mid: [78, 104, 104],
    near: [30, 48, 46],
    sun: [255, 240, 206],
  },
};
const TAU = Math.PI * 2;
const mix = (a, b, t) => a + (b - a) * t;

/** Every speed is a whole number of turns per loop, so the last frame meets the first. */
function frame(light, f, out) {
  const t = f / (FPS * SECS);
  const ridge = (x, turns, k, amp, y) =>
    y +
    Math.sin((x / W) * TAU * k + t * TAU * turns) * amp +
    Math.sin((x / W) * TAU * (k * 2 + 1) + t * TAU * turns * 2) * amp * 0.4;
  const sx = W * 0.68;
  const sy = H * 0.34 + Math.sin(t * TAU) * 6;
  const sea = H * 0.62;
  const beam = t * TAU * 3;
  const lx = W * 0.2;
  const ly = H * 0.415;
  let o = 0;
  const far = [],
    mid = [],
    near = [];
  for (let x = 0; x < W; x++) {
    far.push(ridge(x, 1, 2, 9, H * 0.55));
    mid.push(H * 0.62 - Math.max(0, 1 - Math.abs(x - lx) / 120) ** 1.5 * 44);
    near.push(ridge(x, 2, 1, 10, H * 0.93));
  }
  for (let y = 0; y < H; y++) {
    for (let x = 0; x < W; x++) {
      const sky = Math.min(1, y / (H * 0.6));
      let c = light.sky[0].map((v, i) => mix(v, light.sky[1][i], sky ** 1.4));
      const d = Math.hypot(x - sx, y - sy);
      if (y < sea) {
        if (d < 34) c = light.sun;
        else c = c.map((v, i) => mix(v, light.sun[i], Math.max(0, 1 - d / 210) ** 3 * 0.42));
        const a = Math.atan2(y - ly, x - lx) - beam;
        const w = Math.cos(a);
        const reach = Math.hypot(x - lx, y - ly);
        if (w > 0.985 && reach > 6)
          c = c.map((v, i) => mix(v, light.sun[i], ((w - 0.985) / 0.015) * Math.max(0, 1 - reach / 460) * 0.5));
        if (y > far[x]) c = light.far;
      } else {
        const depth = (y - sea) / (H - sea);
        const wave = Math.sin(y * 0.9 + Math.sin(x * 0.02 + t * TAU * 2) * 3 + t * TAU * 6);
        c = light.mid.map((v, i) => mix(v, light.sky[1][i], 0.36 * (1 - depth)));
        const glint = Math.max(0, 1 - Math.abs(x - sx) / (26 + depth * 90));
        c = c.map((v, i) => mix(v, light.sun[i], glint * 0.55 * (wave > 0.2 ? 1 : 0.25)));
      }
      if (y > mid[x] && y < sea + 3) c = light.near.map((v, i) => mix(v, light.mid[i], 0.35));
      if (Math.abs(x - lx) < 4 && y > ly - 2 && y < sea - 40) c = light.sun.map((v) => v * 0.82);
      if (Math.abs(x - lx) < 6 && y > ly - 7 && y <= ly - 2) c = light.sun;
      if (y > near[x]) c = light.near;
      out[o++] = c[0];
      out[o++] = c[1];
      out[o++] = c[2];
    }
  }
}

for (const [name, light] of Object.entries(LIGHTS)) {
  const dir = `${here}${name}`;
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
  const text = `drawtext=fontfile='${font}':text='%{eif\\:t\\:d\\:2}':x=24:y=20:fontsize=26:fontcolor=white@0.75`;
  const common = [
    '-c:v',
    'libx264',
    '-profile:v',
    'main',
    '-preset',
    'veryslow',
    '-crf',
    '29',
    '-pix_fmt',
    'yuv420p',
    '-g',
    String(FPS * 2),
    '-keyint_min',
    String(FPS * 2),
    '-sc_threshold',
    '0',
    '-c:a',
    'aac',
    '-b:a',
    '64k',
    '-ac',
    '2',
  ];
  const pad =
    'sine=f=110:d=24,volume=0.10[a];sine=f=165:d=24,tremolo=f=0.25:d=0.6,volume=0.07[b];sine=f=247.5:d=24,tremolo=f=0.125:d=0.8,volume=0.04[c];[a][b][c]amix=inputs=3,aresample=48000[out]';
  const ff = spawn(
    'ffmpeg',
    [
      '-v',
      'error',
      '-y',
      '-f',
      'rawvideo',
      '-pix_fmt',
      'rgb24',
      '-s',
      `${W}x${H}`,
      '-r',
      String(FPS),
      '-i',
      '-',
      '-filter_complex',
      `[0:v]${text}[v];${pad}`,
      '-map',
      '[v]',
      '-map',
      '[out]',
      ...common,
      '-f',
      'tee',
      '-flags',
      '+global_header',
      `[f=hls:hls_time=2:hls_playlist_type=vod:hls_segment_filename=${dir}/%02d.seg:bsfs/v=dump_extra=freq=keyframe]${dir}/index.m3u8${name === 'dusk' ? `|[f=mp4:movflags=+faststart]${here}film.mp4` : ''}`,
    ],
    { stdio: ['pipe', 'inherit', 'inherit'] },
  );
  const buf = Buffer.alloc(W * H * 3);
  for (let f = 0; f < FPS * SECS; f++) {
    frame(light, f, buf);
    if (!ff.stdin.write(Buffer.from(buf))) await new Promise((r) => ff.stdin.once('drain', r));
  }
  ff.stdin.end();
  const code = await new Promise((r) => ff.once('close', r));
  if (code !== 0) throw new Error(`ffmpeg ended with ${code}`);
  rmSync(`${dir}/index.m3u8`);
  console.log(name, readdirSync(dir).length, 'pieces');
}
