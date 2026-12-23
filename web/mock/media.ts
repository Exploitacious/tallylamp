import { createReadStream, readFileSync, statSync } from 'node:fs';
import type { IncomingMessage, ServerResponse } from 'node:http';
import { nowMs } from './clock.ts';

/**
 * Television out of a 24 second loop. Live playlists slide with the clock and never end; films are the loop repeated for as long
 * as the film is, so seeking and resuming have somewhere to go.
 */
const DIR = new URL('./media/', import.meta.url);
export const LOOPS = ['dusk', 'night', 'dawn'] as const;
const PIECE = 2;
const PIECES = 12;
const WINDOW = 900; // half an hour of reel

const line = (n: number) => (n % PIECES === 0 ? '#EXT-X-DISCONTINUITY\n' : '');

export function livePlaylist(loop: string, from: number): string {
  const edge = Math.floor(nowMs() / 1000 / PIECE);
  const first = Math.max(Math.floor(from / PIECE), edge - WINDOW);
  let out = `#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:${PIECE}\n#EXT-X-MEDIA-SEQUENCE:${first}\n#EXT-X-DISCONTINUITY-SEQUENCE:${Math.ceil(first / PIECES)}\n`;
  for (let n = first; n < edge; n++) {
    if (n !== first) out += line(n);
    if (n === first || n % PIECES === 0)
      out += `#EXT-X-PROGRAM-DATE-TIME:${new Date(n * PIECE * 1000).toISOString()}\n`;
    out += `#EXTINF:${PIECE}.000,\n${loop}-${String(n % PIECES).padStart(2, '0')}.ts?n=${n}\n`;
  }
  return out;
}

/** A stretch of the past, with its end. */
export function pastPlaylist(loop: string, from: number, to: number): string {
  const first = Math.floor(from / PIECE);
  const last = Math.max(first + 1, Math.floor(to / PIECE));
  let out = `#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:${PIECE}\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-MEDIA-SEQUENCE:${first}\n`;
  for (let n = first; n < last; n++) {
    if (n !== first) out += line(n);
    if (n === first || n % PIECES === 0)
      out += `#EXT-X-PROGRAM-DATE-TIME:${new Date(n * PIECE * 1000).toISOString()}\n`;
    out += `#EXTINF:${PIECE}.000,\n${loop}-${String(n % PIECES).padStart(2, '0')}.ts?n=${n}\n`;
  }
  return `${out}#EXT-X-ENDLIST\n`;
}

export function filmPlaylist(loop: string, seconds: number): string {
  const count = Math.ceil(seconds / PIECE);
  let out = `#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:${PIECE}\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-MEDIA-SEQUENCE:0\n`;
  for (let n = 0; n < count; n++)
    out += `${n ? line(n) : ''}#EXTINF:${PIECE}.000,\n${loop}-${String(n % PIECES).padStart(2, '0')}.ts?n=${n}\n`;
  return `${out}#EXT-X-ENDLIST\n`;
}

export function piece(name: string, res: ServerResponse): boolean {
  const m = /^(dusk|night|dawn)-(\d\d)\.ts$/.exec(name);
  if (!m || Number(m[2]) >= PIECES) return false;
  const body = readFileSync(new URL(`${m[1]}/${m[2]}.seg`, DIR));
  res.writeHead(200, {
    'Content-Type': 'video/mp2t',
    'Content-Length': body.length,
    'Cache-Control': 'private, max-age=600',
  });
  res.end(body);
  return true;
}

/** The film as one file, over range requests. */
export function file(req: IncomingMessage, res: ServerResponse): void {
  const path = new URL('film.mp4', DIR);
  const total = statSync(path).size;
  const m = /^bytes=(\d*)-(\d*)$/.exec(req.headers.range ?? '');
  const from = m?.[1] ? Number(m[1]) : m?.[2] ? total - Number(m[2]) : 0;
  const to = m?.[1] && m[2] ? Math.min(Number(m[2]), total - 1) : total - 1;
  if (from > to || from >= total) {
    res.writeHead(416, { 'Content-Range': `bytes */${total}` }).end();
    return;
  }
  res.writeHead(m ? 206 : 200, {
    'Content-Type': 'video/mp4',
    'Accept-Ranges': 'bytes',
    'Content-Length': to - from + 1,
    ...(m ? { 'Content-Range': `bytes ${from}-${to}/${total}` } : {}),
  });
  createReadStream(path, { start: from, end: to }).pipe(res);
}

/** Subtitles: a line every ten seconds, with the time in it, so being late shows. */
export function subtitles(lang: string): string {
  const two = (n: number) => String(Math.floor(n)).padStart(2, '0');
  const at = (s: number) => `${two(s / 3600)}:${two((s % 3600) / 60)}:${two(s % 60)}.000`;
  const WORDS: Record<string, string[]> = {
    en: [
      'Is that the light?',
      'It has been on all night.',
      'Then somebody is home.',
      'Nobody has been home for years.',
    ],
    fr: [
      'C’est la lumière ?',
      'Elle est restée allumée toute la nuit.',
      'Alors il y a quelqu’un.',
      'Il n’y a plus personne depuis des années.',
    ],
  };
  const words = WORDS[lang] ?? WORDS.en!;
  let out = 'WEBVTT\n\n';
  for (let i = 0; i < 900; i++) out += `${at(i * 10 + 1)} --> ${at(i * 10 + 6)}\n${words[i % words.length]}\n\n`;
  return out;
}
