// @vitest-environment node
/*
 * Text takes a role of docs/DESIGN.md "Type" (styles/tokens.css) and nothing else: a component sets no size, width or weight
 * of its own. What is drawn like a logo or a picture is named below, with why.
 */
import { describe, expect, it } from 'vitest';

const sources = import.meta.glob<string>(['../**/*.{svelte,css}', '!../styles/tokens.css'], {
  query: '?raw',
  import: 'default',
  eager: true,
});

/** Letters that are part of a drawing and scale with it. */
const DRAWINGS = [
  'lib/ui/Icon.svelte', // the seconds inside a skip icon
  'lib/ui/Plate.svelte', // a channel's name drawn as its logo
  'lib/ui/Sleeve.svelte', // a cover drawn for a title that came without one
  'lib/ui/TuningCard.svelte', // a test card, scaled whole
  'frame/Avatar.svelte', // an initial drawn to its box
];
/** A size somebody chose for themselves. */
const THEIRS: Record<string, string[]> = {
  'routes/settings/You.svelte': ['calc(var(--t-body) * var(--size))'], // the sample of the subtitle size being chosen
};
/*
 * Pages that are moved to the roles on a branch of their own. Each must still have something to move, so that this list only
 * gets shorter: take a file off it when it is done.
 */
const PENDING: string[] = [
  'events/Board.svelte',
  'frame/PairCode.svelte',
  'guide/Grid.svelte',
  'guide/Reader.svelte',
  'routes/Channel.svelte',
  'routes/Pair.svelte',
  'routes/search/SearchPanel.svelte',
  'routes/search/Start.svelte',
  'routes/titles/EpisodeRow.svelte',
  'watch/Banner.svelte',
  'watch/Company.svelte',
  'watch/Numbers.svelte',
  'watch/Subtitles.svelte',
  'watch/Titles.svelte',
];

const ROLE = /^var\(--t-(?:display|title|head|label|value|body|small|cell|digits|digits-s)(?:-w|-wt)?\)$/;
const ALLOWED = [ROLE, /^var\(--t-button-wt\)$/, /^inherit$/, /^max\(var\(--t-value\), 16px\)$/];

const PROPERTY = 'font|font-size|font-weight|font-stretch|font-width|font-variation-settings';
/** In a style block or attribute, and as a `style:` directive. */
const SET = [
  new RegExp(`(?<![-\\w:])(${PROPERTY})\\s*:\\s*([^;}"]+)`, 'g'),
  new RegExp(`style:(${PROPERTY})=(?:"([^"]*)"|\\{([^}]*)\\})`, 'g'),
];

/** `name: value` of every declaration that sets how large, wide or heavy text is. */
export function declared(code: string): [string, string][] {
  const bare = code.replace(/\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g, '');
  return SET.flatMap((re) =>
    [...bare.matchAll(re)].map((m): [string, string] => [
      m[1]!,
      (m[2] ?? m[3] ?? '')
        .replace(/\s+/g, ' ')
        .replace(/ !important$/, '')
        .trim(),
    ]),
  );
}

const off = (name: string, code: string) =>
  declared(code)
    .filter(([, value]) => !ALLOWED.some((r) => r.test(value)) && !THEIRS[name]?.includes(value))
    .map(([what, value]) => `${name}: ${what}: ${value}`);

describe('how text is set', () => {
  const files = Object.entries(sources)
    .map(([path, code]) => [path.replace(/^\.\.\//, '').replace(/^\.\//, 'styles/'), code] as const)
    .filter(([name]) => !DRAWINGS.includes(name));

  it('is read from the app', () => {
    expect(files.length).toBeGreaterThan(100);
    const probe = `<style>.a { font-size: 1.1rem; font: inherit; } .b { font-weight: var(--t-label-wt); }</style>
      <p style:font-size="{n}em" style="font-stretch: 84%">x</p>`;
    expect(off('probe', probe)).toEqual([
      'probe: font-size: 1.1rem',
      'probe: font-stretch: 84%',
      'probe: font-size: {n}em',
    ]);
  });

  it('takes a role and sets no size, width or weight of its own', () => {
    expect(files.filter(([name]) => !PENDING.includes(name)).flatMap(([name, code]) => off(name, code))).toEqual([]);
  });

  it('keeps no page on the list of those still to move once it has', () => {
    const done = PENDING.filter((p) => !off(p, files.find(([name]) => name === p)?.[1] ?? '').length);
    expect(done).toEqual([]);
  });
});
