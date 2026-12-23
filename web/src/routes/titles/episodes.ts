import type { EpisodeLine, Season, Target, TitlePage } from '../../lib/api';
import { left, place } from '../../lib/format/time';

/** What a title's page works out from the server's answer: what the big button does, which episode is next, what to fold. */

/** Specials have no place in the story, so they come last whatever number the provider gave them. */
export function inOrder(seasons: readonly Season[]): Season[] {
  return [...seasons].sort((a, b) => Number(a.number === 0) - Number(b.number === 0) || a.number - b.number);
}
export const seasonName = (s: Season) => (s.number === 0 ? s.name || 'Specials' : s.name || `Season ${s.number}`);

/** "s:x/2/4": the show, the season, the episode. */
export function parts(key: string): { show: string; season: number; number: number } | undefined {
  const [show, s, n] = key.split('/');
  return show && s && n ? { show, season: Number(s), number: Number(n) } : undefined;
}
const code = (key: string) => {
  const p = parts(key);
  return p ? (p.season === 0 ? `special ${p.number}` : `S${p.season} E${p.number}`) : '';
};

export interface Primary {
  label: string;
  target: Target;
  /** There is a place to go back on: the other button starts from the beginning. */
  resumes: boolean;
  /** The episode it is about. */
  episode?: string;
}

/**
 * What the big button says and does. It never promises more than it knows: a show whose episodes have not arrived has no
 * button yet, and one that was watched to the end says so.
 */
/** What the big button says while the very thing it would start is on in the corner. */
export const onNow = (main: Primary | undefined, playing: string | undefined): boolean =>
  !!main && playing === (main.episode ?? main.target.key);

export function primary(page: TitlePage, seen: (e: { key: string; seen: boolean }) => boolean): Primary | undefined {
  if (page.card.kind !== 'show') {
    const p = page.card.progress ?? page.resume?.progress;
    const target = { key: page.card.key };
    if (p) return { label: `Resume, ${place(p.pos)}`, target, resumes: true };
    return { label: page.card.seen ? 'Watch again' : 'Play', target, resumes: false };
  }
  const story = inOrder(page.seasons ?? []).filter((s) => s.number > 0 || page.seasons?.length === 1);
  const all = story.flatMap((s) => s.episodes);
  const next = page.resume && parts(page.resume.key) ? page.resume : undefined;
  if (all.length && all.every(seen))
    return {
      label: `Watch again from ${code(all[0]!.key)}`,
      target: { key: all[0]!.key, at: 0 },
      resumes: false,
      episode: all[0]!.key,
    };
  const key = next?.key ?? all[0]?.key;
  if (!key) return undefined;
  if (next?.progress)
    // the server gives a place only where there is one to go on from
    return {
      label: `Resume ${code(key)}${next.progress.dur ? `, ${left(next.progress.dur - next.progress.pos)}` : ''}`,
      target: { key },
      resumes: true,
      episode: key,
    };
  return { label: `Play ${code(key)}`, target: { key }, resumes: false, episode: key };
}

/**
 * How many episodes to fold away above the next one: those already watched, when there are enough of them to be in the
 * way. The list then opens where the person is without the page moving under them.
 */
export function folded(
  episodes: readonly EpisodeLine[],
  next: string | undefined,
  seen: (e: EpisodeLine) => boolean,
): number {
  const at = episodes.findIndex((e) => e.key === next);
  return at > 2 && episodes.slice(0, at).every(seen) ? at : 0;
}

/** Every episode up to and including this one that is not marked yet, in the order of the story. */
export function upTo(seasons: readonly Season[], key: string, seen: (e: EpisodeLine) => boolean): string[] {
  const mine = seasons.find((s) => s.episodes.some((e) => e.key === key));
  // A special stands alone, and marking the story does not mark the specials.
  const line =
    mine?.number === 0
      ? mine.episodes
      : inOrder(seasons)
          .filter((s) => s.number > 0)
          .flatMap((s) => s.episodes);
  const at = line.findIndex((e) => e.key === key);
  return line
    .slice(0, at + 1)
    .filter((e) => !seen(e))
    .map((e) => e.key);
}

/** A trailer is the provider's text: only a real web address becomes a link. */
export function trailerUrl(raw: string | undefined): string | undefined {
  if (!raw) return undefined;
  if (/^[\w-]{11}$/.test(raw)) return `https://www.youtube.com/watch?v=${raw}`;
  try {
    const u = new URL(raw);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : undefined;
  } catch {
    return undefined;
  }
}
