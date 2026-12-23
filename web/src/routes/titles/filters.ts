import type { BrowseQuery, ShelfKind } from '../../lib/api';
import { langName, listWords } from '../../lib/format/langs';
import { many } from '../../lib/format/words';

/** What the wall is narrowed to. It lives in the address, so a link, Back and a bookmark all mean the same wall. */
export type Sort = NonNullable<BrowseQuery['sort']>;
export type Filters = Omit<BrowseQuery, 'offset' | 'limit' | 'sort'> & { sort: Sort };

export const SORTS: { value: Sort; label: string }[] = [
  { value: 'new', label: 'New' },
  { value: 'rating', label: 'Rating' },
  { value: 'year', label: 'Year' },
  { value: 'title', label: 'A to Z' },
];

/** Reads the address. Anything it does not know is left out, so a stale link still opens a wall. */
export function readFilters(q: URLSearchParams): Filters {
  const sort = q.get('sort') as Sort;
  const out: Filters = { sort: SORTS.some((s) => s.value === sort) ? sort : 'new' };
  for (const k of ['genre', 'decade', 'lang', 'collection', 'q'] as const) {
    const v = q.get(k)?.trim();
    if (v) out[k] = v;
  }
  const rating = Number(q.get('rating'));
  if (rating > 0 && rating <= 10) out.rating = rating;
  for (const k of ['uhd', 'hdr', 'surround', 'subs', 'unseen', 'house'] as const)
    if (q.get(k) === '1' || q.get(k) === 'true') out[k] = true;
  return out;
}

/** What is in the file. It is learned a few titles at a time, so these say how far that has come. */
export const FORMATS = ['uhd', 'hdr', 'surround', 'subs'] as const;
export const NARROWING = [
  'genre',
  'decade',
  'rating',
  'lang',
  ...FORMATS,
  'unseen',
  'house',
  'collection',
  'q',
] as const;
export type Narrowing = (typeof NARROWING)[number];
export const active = (f: Filters): Narrowing[] => NARROWING.filter((k) => f[k] !== undefined);

/** A name for an id the server has not sent its name for yet: "science-fiction" is "Science fiction". */
export const unslug = (id: string) => id.charAt(0).toUpperCase() + id.slice(1).replace(/-/g, ' ');

interface Names {
  genre?: string | undefined;
  collection?: string | undefined;
}

/** One filter in words, for its button and its chip. */
export function filterWord(k: Narrowing, f: Filters, names: Names = {}): string {
  switch (k) {
    case 'genre':
      return names.genre ?? unslug(f.genre ?? '');
    case 'collection':
      return names.collection ?? unslug(f.collection ?? '');
    case 'decade':
      return `${f.decade}s`;
    case 'rating':
      return `${f.rating} and up`;
    case 'lang':
      return f.lang === 'any' ? 'Any language' : langName(f.lang ?? '');
    case 'uhd':
      return '4K';
    case 'hdr':
      return 'HDR';
    case 'surround':
      return '5.1 sound';
    case 'subs':
      return 'Subtitles';
    case 'unseen':
      return 'Not watched';
    case 'house':
      return 'In the house';
    case 'q':
      return `"${f.q}"`;
  }
}

/** What stands above the wall, as a sentence with an honest number: "42 crime movies from the 1970s in English". */
export function wallWords(
  shelf: ShelfKind,
  total: number | undefined,
  f: Filters,
  names: Names,
  mine: readonly string[],
): string {
  const kind = f.genre ? `${(names.genre ?? unslug(f.genre)).toLowerCase()} ` : '';
  const one = `${kind}${shelf === 'films' ? 'movie' : 'show'}`;
  const langs = f.lang ? (f.lang === 'any' ? [] : [f.lang]) : mine;
  const parts = [
    total === undefined ? `${one.charAt(0).toUpperCase()}${one.slice(1)}s` : total ? many(total, one) : `No ${one}s`,
    f.collection ? `in ${names.collection ?? unslug(f.collection)}` : '',
    f.decade ? `from the ${f.decade}s` : '',
    f.lang === 'any'
      ? 'in any language'
      : langs.length > 3
        ? 'in your languages'
        : `in ${listWords(langs.map(langName), 'or')}`,
  ];
  const tail = [
    f.q ? `called "${f.q}"` : '',
    f.rating ? `rated ${f.rating} and up` : '',
    [f.uhd && '4K', f.hdr && 'HDR'].filter(Boolean).length
      ? `in ${[f.uhd && '4K', f.hdr && 'HDR'].filter(Boolean).join(' ')}`
      : '',
    f.surround ? 'with 5.1 sound' : '',
    f.subs ? 'with subtitles' : '',
    f.unseen ? 'not watched yet' : '',
    f.house ? 'already in the house' : '',
  ].filter(Boolean);
  return [parts.filter(Boolean).join(' '), ...tail].join(', ');
}

/** How much of an answer about what is in the files can be relied on. */
export function knownWords(shelf: ShelfKind, page: { of?: number; known?: number } | undefined, f: Filters): string {
  if (!page?.of || !FORMATS.some((k) => f[k])) return '';
  const what = many(page.of, shelf === 'films' ? 'movie' : 'show');
  if ((page.known ?? 0) >= page.of) return '';
  const label = f.uhd || f.subs ? ' The rest go by their label.' : ' There may be more among the rest.';
  return `What is in the file is known for ${many(page.known ?? 0, '').trim()} of ${what} so far.${label}`;
}
