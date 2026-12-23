import type { model } from '../lib/api';

type Quality = model.Quality;
const CODECS: Record<string, string> = {
  h264: 'H.264',
  hevc: 'HEVC',
  h265: 'HEVC',
  av1: 'AV1',
  mpeg2: 'MPEG-2',
  mpeg2video: 'MPEG-2',
  aac: 'AAC',
  ac3: 'Dolby Digital',
  eac3: 'Dolby Digital Plus',
  dts: 'DTS',
  mp2: 'MP2',
  mp3: 'MP3',
  opus: 'Opus',
};
export const codec = (c: string | undefined): string => (c ? (CODECS[c.toLowerCase()] ?? c.toUpperCase()) : '');

/** "8.1 Mbps", "640 kbps". */
export const rate = (kbps: number): string =>
  kbps >= 1000 ? `${(kbps / 1000).toFixed(kbps >= 10_000 ? 0 : 1)} Mbps` : `${Math.round(kbps)} kbps`;

/** "1080p60": only what playing it has shown. */
export function measured(q: Quality): string {
  if (!q.measured || !q.height) return '';
  const fps = q.fps ? Math.round(q.fps) : 0;
  return `${q.height}${q.interlace ? 'i' : 'p'}${fps > 30 ? fps : ''}${q.hdr ? ' HDR' : ''}`;
}
/** "1080p60, 8.1 Mbps". */
export const qualityWords = (q: Quality): string =>
  [measured(q), q.measured && q.kbps ? rate(q.kbps) : ''].filter(Boolean).join(', ');

/** "stereo", "5.1". */
export const channels = (n: number | undefined): string =>
  n === undefined ? '' : ({ 1: 'mono', 2: 'stereo', 6: '5.1', 8: '7.1' }[n] ?? `${n} channels`);
