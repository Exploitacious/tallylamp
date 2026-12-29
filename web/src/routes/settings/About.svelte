<script lang="ts">
  import { api, session, type DetailsWork } from '../../lib/api';
  import type { ActionId, Binding } from '../../lib/focus';
  import { KEYMAP } from '../../lib/focus/keymap-all';
  import { keyLabel, KEYWORDS } from '../../lib/focus/keywords';
  import { count } from '../../lib/format/words';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import { KeyHint, Progress, Wordmark } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { shows } from './facts.svelte';
  import Item from './Item.svelte';
  import { later } from '../../lib/api/later';

  let version = $state<string>();
  let unread = $state('');
  const read = () => {
    unread = '';
    return later.health().then(
      (h) => (version = h.version),
      (e: Error) => (unread = e.message),
    );
  };
  $effect(() => void read());
  const c = $derived(session.boot?.catalog);
  const w = $derived(c?.work);
  /** What went in and what came out: the reason the lists are short. */
  const tidy = $derived(
    c && w
      ? [
          {
            from: w.liveRows,
            what: 'live TV entries',
            to: `${count(c.channels)} channels and ${count(c.events)} games and shows`,
          },
          { from: w.filmRows, what: 'movie entries', to: `${count(c.films)} movies` },
          { from: w.showRows, what: 'show entries', to: `${count(c.shows)} shows` },
        ]
      : [],
  );
  // The job that learns about titles moves on while the page is open.
  let learned = $state.raw<DetailsWork | undefined>(session.boot?.catalog.details);
  $effect(() => {
    let on = true;
    const look = () =>
      void api.boot().then(
        (b) => on && (learned = b.catalog?.details),
        () => undefined, // the last numbers will do
      );
    look();
    const t = setInterval(look, 15_000);
    return () => {
      on = false;
      clearInterval(t);
    };
  });
  const LEARNING: Record<string, string> = {
    off: 'Title details are turned off in Storage and recording.',
    working: 'Updating now.',
    waiting: 'Waiting for the provider connection.',
    resting: 'The provider is unavailable. Tallylamp tries again later.',
    enough: 'Daily limit reached. Updates continue tomorrow.',
    done: 'All title details are up to date.',
  };
  const groups = $derived.by(() => {
    const by = new Map<string, Binding[]>();
    for (const b of KEYMAP as readonly Binding[]) {
      const { group } = KEYWORDS[b.id as ActionId];
      if (!b.quiet) by.set(group, [...(by.get(group) ?? []), b]);
    }
    return [...by];
  });
  const shown = (b: Binding) =>
    b.id === 'digit'
      ? ['0', '9']
      : b.keys
          .filter((k) => !/^(?:Media|Channel|Color|Back$|Guide$|Info$|Last$|Subtitle$|Search$|Audio)/.test(k))
          .slice(0, 2);
  const LICENSES = [
    { name: 'Archivo', by: 'The Archivo Project Authors', license: 'SIL Open Font License 1.1' },
    { name: 'hls.js', by: 'Dailymotion and contributors', license: 'Apache License 2.0' },
    { name: 'Svelte', by: 'Rich Harris and contributors', license: 'MIT License' },
    { name: 'SQLite', by: 'D. Richard Hipp and others, in Go by modernc.org', license: 'Public domain, BSD 3-Clause' },
    { name: 'golang.org/x', by: 'The Go Authors', license: 'BSD 3-Clause License' },
  ];
</script>

<section>
  <Item id="version" read>
    <div class="mark"><Wordmark size={1.5} /></div>
    <!-- prettier-ignore -->
    <p class="t-body num">{version ? `Version ${version}` : unread ? 'Version unknown' : 'Loading the version'}<span class="ink-2">, build {session.boot?.build ?? 'unknown'}</span></p>
    {#if unread}<Unread title="Couldn't load the version" why={unread} again={read} />{/if}
  </Item>
  <Item id="curator" read title="Catalog summary">
    <CatalogLine />
    {#if tidy.length && w}
      <ul class="tidy num">
        {#each tidy as t (t.what)}
          <li>
            <span class="t-head">{count(t.from)}</span><span class="t-body">{t.what} became {t.to}.</span>
          </li>
        {/each}
      </ul>
      <p class="t-body ink-2 num">
        {count(w.dividers)} entries were only headings, {count(w.emptySlots)} event channels had nothing in them, and {count(
          w.loops,
        )} play one show around the clock and have their own place in the guide. Nothing was thrown away: every original name
        is listed with the feeds and versions it belongs to, and search finds it.
      </p>
    {/if}
  </Item>
  {#if learned && learned.of > 0}
    <Item id="learned" read title="Title details">
      <p class="t-body num">
        {count(learned.known)} of the {count(learned.of)} titles you're most likely to want have details.
      </p>
      <div class="learned"><Progress value={learned.known / learned.of} label="Titles with details" /></div>
      <p class="t-body ink-2 num">
        {LEARNING[learned.state] ?? ''}
        {learned.today ? `${count(learned.today)} checked today, at most ${count(learned.most)}.` : ''}
      </p>
    </Item>
  {/if}
</section>

{#if shows('keys')}
  <section>
    <Item id="keys" read>
      <h2 class="t-head">Keyboard shortcuts</h2>
      <div class="keys">
        {#each groups as [name, list] (name)}
          <div class="set">
            <h3 class="t-label ink-2">{name}</h3>
            <dl>
              {#each list as b (`${b.scope}${b.id}`)}
                <div>
                  <dt class="t-label">{keyLabel(b.id as ActionId, session.prefs)}</dt>
                  <dd>
                    {#each shown(b) as k, i (k)}{#if i > 0}<span class="t-small ink-3">
                          {b.id === 'digit' ? 'to' : 'or'}
                        </span>{/if}<KeyHint keys={k} />{/each}
                  </dd>
                </div>
              {/each}
            </dl>
          </div>
        {/each}
      </div>
    </Item>
  </section>
{/if}

<section>
  <Item id="licenses" read>
    <h2 class="t-head">Open-source licenses</h2>
    <ul class="licenses">
      {#each LICENSES as l (l.name)}
        <li><span class="t-label">{l.name}</span><span class="t-small ink-2">{l.by}. {l.license}.</span></li>
      {/each}
    </ul>
    <p class="t-body ink-2">Your provider supplies the channels, movies and program listings.</p>
  </Item>
</section>

<style>
  .mark {
    margin-bottom: var(--s12);
  }
  .tidy {
    display: grid;
    gap: var(--s8);
  }
  .tidy li {
    display: grid;
    grid-template-columns: 5.5rem minmax(0, 1fr);
    align-items: baseline;
    gap: var(--s12);
  }
  .tidy .t-head {
    text-align: right;
  }
  /* Large text on a phone: the number stands over what it counts. */
  @media (max-width: 18rem) {
    .tidy li {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .tidy .t-head {
      text-align: left;
    }
  }
  .learned {
    max-width: 24rem;
    margin-block: var(--s8);
  }
  .keys {
    columns: 17rem;
    column-gap: var(--s32);
  }
  .set {
    break-inside: avoid;
    margin-bottom: var(--s24);
  }
  dl > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
    min-height: 2rem;
    box-shadow: 0 1px var(--line-1);
  }
  dd {
    display: flex;
    flex: none;
    align-items: center;
    gap: 0.375rem;
  }
  .licenses {
    display: grid;
    gap: var(--s12);
    margin-bottom: var(--s16);
  }
  .licenses li {
    display: grid;
    gap: 0.125rem;
  }
</style>
