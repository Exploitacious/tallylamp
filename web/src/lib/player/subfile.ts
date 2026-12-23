/**
 * Subtitles from a file on this screen: `.srt` and `.vtt`, as they come from anywhere. Read here and drawn like all others; nothing is
 * sent anywhere.
 */
const TIME = /(?:(\d{1,3}):)?(\d{1,2}):(\d{2})[.,](\d{1,3})\s*-->\s*(?:(\d{1,3}):)?(\d{1,2}):(\d{2})[.,](\d{1,3})/;
/** A film with subtitles for a whole season is not a subtitle file. */
export const LARGEST = 5_000_000;

const secs = (h: string | undefined, m: string, s: string, ms: string) =>
  Number(h ?? 0) * 3600 + Number(m) * 60 + Number(s) + Number(ms.padEnd(3, '0')) / 1000;

/** One thing to show: from, to, and the words with line breaks in them. */
export interface Spoken {
  from: number;
  to: number;
  text: string;
}

/** Files older than UTF-8 are in the Western code page more often than in any other. */
export function decode(bytes: ArrayBuffer): string {
  const b = new Uint8Array(bytes);
  if (b[0] === 0xff && b[1] === 0xfe) return new TextDecoder('utf-16le').decode(bytes);
  if (b[0] === 0xfe && b[1] === 0xff) return new TextDecoder('utf-16be').decode(bytes);
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder('windows-1252').decode(bytes);
  }
}

/** In the order they are spoken. Empty when it is no subtitle file. */
export function parse(text: string): Spoken[] {
  const out: Spoken[] = [];
  for (const block of text.replace(/\r\n?/g, '\n').split(/\n[ \t]*\n+/)) {
    const lines = block.split('\n');
    const at = lines.findIndex((l) => TIME.test(l));
    const t = at < 0 ? undefined : TIME.exec(lines[at]!);
    if (!t) continue;
    const from = secs(t[1], t[2]!, t[3]!, t[4]!);
    const to = secs(t[5], t[6]!, t[7]!, t[8]!);
    // Colors, fonts and places belong to the person here. Slanted words stay slanted.
    const words = lines
      .slice(at + 1)
      .join('\n')
      .replace(/\{\\[^}]*\}/g, '')
      .replace(/<(?!\/?i>)[^>\n]*>/gi, '')
      .trim();
    if (words && to > from) out.push({ from, to, text: words });
  }
  return out.sort((a, b) => a.from - b.from);
}
