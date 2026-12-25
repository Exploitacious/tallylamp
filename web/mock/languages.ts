import type { Built } from './catalog.ts';

/** What is spoken and subtitled, and what a person who has only some languages can follow. */
export const LANG: Record<string, string> = {
  en: 'English',
  fr: 'French',
  es: 'Spanish',
  de: 'German',
  ja: 'Japanese',
  ko: 'Korean',
  tr: 'Turkish',
};
const name = (code: string) => LANG[code] ?? code;

/** Spoken in a language of theirs, dubbed included. */
const spoken = (b: Built, mine: readonly string[]) => !!b.title.langs?.some((l) => mine.includes(l));

/** Whether it stays in a list with this way of following. The subtitles of the pretend titles are English. */
export function follows(b: Built, follow: string, mine: readonly string[]): boolean {
  if (follow === 'all' || spoken(b, mine)) return true;
  return follow === 'read' && !!b.subs && mine.includes('en');
}

/** The mark on a card: what is spoken, when that is not theirs. */
export function speech(b: Built, mine: readonly string[]): string {
  return spoken(b, mine) ? '' : name(b.title.langs?.[0] ?? '');
}

/** The line on a title's page: said when it was not made in a language of theirs. */
export function speechLine(b: Built, mine: readonly string[]): string {
  const orig = b.title.orig;
  if (!orig || mine.includes(orig)) return '';
  const theirs = name(mine[0] ?? 'en');
  if (spoken(b, mine)) return `${name(orig)}, dubbed in ${theirs}`;
  if (b.subs && mine.includes('en')) return `${name(orig)} with English subtitles`;
  return `${name(orig)}. No ${theirs} sound or subtitles that we know of`;
}
