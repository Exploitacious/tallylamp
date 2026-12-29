<script lang="ts">
  import { session, type Browse, type ShelfKind } from '../../lib/api';
  import { langName } from '../../lib/format/langs';
  import { many } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { Button, Chips, Select, Sheet } from '../../lib/ui';
  import FilterMenu, { type FilterOption } from './FilterMenu.svelte';
  import { active, filterWord, SORTS, type Filters, type Narrowing } from './filters';

  /** The bar over the wall: every filter in reach on a wide screen, one button and a sheet on a phone. */
  interface Props {
    shelf: ShelfKind;
    filters: Filters;
    /** The first page: its genres, decades and languages with their counts. */
    page: Browse | undefined;
    onchange: (change: Partial<Record<keyof Filters, Filters[keyof Filters] | undefined>>) => void;
  }
  let { shelf, filters, page, onchange }: Props = $props();

  const set = (change: Parameters<Props['onchange']>[0]) => onchange(change);
  const from = (list: Browse['genres'], own: string | undefined, name: (id: string) => string): FilterOption[] => {
    const out = (list ?? []).map((f) => ({ value: f.id, label: f.name || name(f.id), count: f.count }));
    if (own && !out.some((o) => o.value === own)) out.unshift({ value: own, label: name(own), count: 0 });
    return out;
  };
  // The lists of the last answer stay until the next one is here, so a menu never empties under the pointer.
  let last = $state.raw<Browse>();
  $effect.pre(() => {
    if (page) last = page;
  });
  const genres = $derived(
    from((page ?? last)?.genres, filters.genre, (id) => filterWord('genre', { ...filters, genre: id })),
  );
  const decades = $derived(from((page ?? last)?.decades, filters.decade, (id) => `${id}s`));
  const langs = $derived([
    ...from((page ?? last)?.langs, filters.lang === 'any' ? undefined : filters.lang, langName),
    { value: 'any', label: 'Any language' },
  ]);
  const ratings: FilterOption[] = [9, 8, 7, 6, 5].map((n) => ({ value: String(n), label: `${n} and up` }));
  const names = $derived({ genre: genres.find((g) => g.value === filters.genre)?.label });
  const word = (k: Narrowing) => filterWord(k, filters, names);
  const on = $derived(active(filters));
  /** Filters that have no button of their own: they came with a link. */
  const extra = $derived(on.filter((k) => k === 'collection' || k === 'q'));
  const clear = () => set(Object.fromEntries(on.map((k) => [k, undefined])));

  const subtitles = $derived(
    ['off', 'auto', ''].includes(session.prefs.subtitles)
      ? (session.prefs.languages[0] ?? 'en')
      : session.prefs.subtitles,
  );
  const toggles = $derived([
    { value: 'uhd' as const, label: '4K' },
    { value: 'hdr' as const, label: 'HDR' },
    { value: 'surround' as const, label: '5.1 audio' },
    { value: 'subs' as const, label: `${langName(subtitles)} subtitles` },
    { value: 'unseen' as const, label: 'Unwatched' },
    { value: 'house' as const, label: 'Saved on server' },
  ]);
  let open = $state(false);
  /** In the sheet a second press on what is chosen takes it off again. */
  const flip = (k: 'genre' | 'decade' | 'lang') => (v: string) => set({ [k]: filters[k] === v ? undefined : v });
</script>

{#snippet sort()}
  <Select label="Sort" inline value={filters.sort} options={SORTS} onchange={(s) => set({ sort: s })} />
{/snippet}

{#if look.frame === 'phone'}
  <div class="bar" data-nav={look.remote ? 'row' : undefined}>
    <Button icon="filter" pressed={on.length > 0} onclick={() => (open = true)}>
      Filters{on.length ? `, ${on.length} on` : ''}
    </Button>
    <span class="right">{@render sort()}</span>
  </div>
  {#if on.length}
    <div class="taken">
      <Chips
        label="Active filters. Press one to remove it."
        chips={on.map((k) => ({ value: k, label: word(k), icon: 'close' as const }))}
        value={[]}
        onchange={(k) => set({ [k]: undefined })}
      />
    </div>
  {/if}
  <Sheet bind:open title="Filters">
    <div class="groups">
      <Chips
        label="Only"
        wrap
        value={toggles.filter((t) => filters[t.value]).map((t) => t.value)}
        chips={toggles}
        onchange={(k) => set({ [k]: filters[k] ? undefined : true })}
      />
      {#each [{ k: 'genre' as const, name: 'Genre', list: genres }, { k: 'decade' as const, name: 'Years', list: decades }, { k: 'lang' as const, name: 'Language', list: langs }] as g (g.k)}
        {#if g.list.length}
          <section>
            <h3 class="t-label ink-2">{g.name}</h3>
            <Chips label={g.name} wrap value={filters[g.k]} chips={g.list.slice(0, 24)} onchange={flip(g.k)} />
          </section>
        {/if}
      {/each}
      <section>
        <h3 class="t-label ink-2">Rating</h3>
        <Chips
          label="Rating"
          wrap
          value={filters.rating ? String(filters.rating) : undefined}
          chips={ratings}
          onchange={(v) => set({ rating: Number(v) === filters.rating ? undefined : Number(v) })}
        />
      </section>
    </div>
    {#snippet actions()}
      {#if on.length}<Button onclick={clear}>Clear all</Button>{/if}
      <Button kind="primary" busy={!page} onclick={() => (open = false)}>
        {page
          ? page.total
            ? `Show ${many(page.total, shelf === 'films' ? 'movie' : 'show')}`
            : 'No matches'
          : 'Counting'}
      </Button>
    {/snippet}
  </Sheet>
{:else}
  <div class="bar" data-nav={look.remote ? 'row' : undefined} data-enter="last">
    <FilterMenu
      name="Genre"
      any="Any genre"
      value={filters.genre}
      label={word('genre')}
      options={genres}
      onchange={(genre) => set({ genre })}
    />
    <FilterMenu
      name="Years"
      any="Any year"
      value={filters.decade}
      label={word('decade')}
      options={decades}
      onchange={(decade) => set({ decade })}
    />
    <FilterMenu
      name="Rating"
      any="Any rating"
      value={filters.rating ? String(filters.rating) : undefined}
      label={word('rating')}
      options={ratings}
      onchange={(v) => set({ rating: v ? Number(v) : undefined })}
    />
    <FilterMenu
      name="Language"
      any="My languages"
      value={filters.lang}
      label={word('lang')}
      options={langs}
      onchange={(lang) => set({ lang })}
    />
    {#each toggles as t (t.value)}
      <Button
        size="s"
        pressed={!!filters[t.value]}
        class="flip"
        onclick={() => set({ [t.value]: filters[t.value] ? undefined : true })}
      >
        {t.label}
      </Button>
    {/each}
    {#each extra as k (k)}
      <Button size="s" icon="close" pressed class="flip" onclick={() => set({ [k]: undefined })}>{word(k)}</Button>
    {/each}
    {#if on.length > 1}<Button size="s" kind="quiet" class="flip" onclick={clear}>Clear all</Button>{/if}
    <span class="right">{@render sort()}</span>
  </div>
{/if}

<style>
  .bar {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .bar > :global(.flip) {
    min-height: calc(var(--control) - 0.25rem);
  }
  .right {
    margin-left: auto;
  }
  .right :global(button) {
    min-height: calc(var(--control) - 0.25rem);
  }
  .taken {
    margin-top: var(--s4);
  }
  .groups {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
  }
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s8);
  }
</style>
