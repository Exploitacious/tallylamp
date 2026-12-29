import type { Card } from '../api/types';
import { clockTime, when } from './time';

/** A recording by hand that nobody named goes by its channel, which is what stands under it as well. */
const byChannel = (c: Card) => c.kind === 'recording' && c.sub === c.title && !!c.starts;
/** Of such a one, its day and hour: they are what tells it from the next. */
export const hourOf = (c: Card, now: number, h24: boolean) => (byChannel(c) ? when(c.starts!, now, h24) : undefined);
/** What stands under a card's name. */
export const subOf = (c: Card, now: number, h24: boolean) => hourOf(c, now, h24) ?? c.sub;
/** What a sentence or a menu calls it, where no hours stand beside it: "Marigold at 6:15 PM". */
export const calledOf = (c: Card, h24: boolean) =>
  byChannel(c) ? `${c.title} at ${clockTime(c.starts!, h24)}` : c.title;

/** "26,502". By hand for the same reason as the times (time.ts). */
export const count = (n: number) => String(Math.round(n)).replace(/\B(?=(?:\d{3})+$)/g, ',');
/** "26,502 movies", "1 movie" */
export const many = (n: number, one: string, more = `${one}s`) => `${count(n)} ${n === 1 ? one : more}`;
/** "4.2 GB" */
export function size(bytes: number): string {
  // Nothing is nothing: "1 MB" is for the little that is there.
  if (bytes <= 0) return '0 MB';
  const gb = bytes / 1e9;
  return gb >= 100
    ? `${Math.round(gb)} GB`
    : gb >= 1
      ? `${gb.toFixed(1)} GB`
      : `${Math.max(1, Math.round(bytes / 1e6))} MB`;
}
/** The quiet line under a poster: "1972, 9.2". Never more than two facts. */
export function facts(c: Pick<Card, 'year' | 'rating'>): string {
  return [c.year ? String(c.year) : '', c.rating ? c.rating.toFixed(1) : ''].filter(Boolean).join(', ');
}
/** The shortest form of a channel's name that still says which one, for a plate without a logo. */
export function shortName(name: string): string {
  const words = name
    .replace(/^the\s+|\b(?:channel|network|television|tv)\b/gi, '')
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (words.length === 0) return name.slice(0, 6);
  const first = words.join(' ');
  if (first.length <= 9) return first;
  if (words.length === 1) return first.slice(0, 9);
  const head = words[0]!;
  // A station is its network and number: "ABC 25" of "ABC 25 Fairmont". Letters that are a name already stay together.
  if (/^[A-Z][A-Z0-9+]{1,5}$|^Fox$/.test(head)) return /^\d{1,3}$/.test(words[1]!) ? `${head} ${words[1]}` : head;
  return head.length <= 9 && head.length >= 4
    ? head
    : words.map((w) => (/^\d+$/.test(w) ? w : w[0]!.toUpperCase())).join('');
}
/** The letters a scoreboard has for a team: "Lumberjacks" is LUM, "Marlow United" is MU. */
export function teamCode(name: string): string {
  const words = name
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .split(/[\s-]+/)
    .filter(Boolean);
  if (words.length === 0) return name.slice(0, 3).toUpperCase();
  const code = words.length === 1 ? words[0]!.slice(0, 3) : words.map((w) => w[0]).join('');
  return code.slice(0, 4).toUpperCase();
}
/** "S2 E4" out of an episode key. */
export function episodeCode(key: string): string {
  const [, s, e] = key.split('/');
  return s && e ? `S${s} E${e}` : '';
}

/**
 * A wall of posters draws four episodes of one show alike: the line under each says which it is. A pick's line already says why it
 * is there, and keeps saying that.
 */
export function toldApart<C extends { kind: string; key: string; sub?: string; why?: string }>(card: C): C {
  if (card.kind !== 'episode' || card.why) return card;
  const why = [episodeCode(card.key), card.sub].filter(Boolean).join(', ');
  return why ? { ...card, why } : card;
}
