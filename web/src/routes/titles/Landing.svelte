<script lang="ts">
  import { data, nothing, session, type ShelfKind } from '../../lib/api';
  import { count } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { Button, CardShelf, Chips, EmptyState, Skeleton } from '../../lib/ui';
  import { router } from '../../router';
  import BrowseSwitch from './BrowseSwitch.svelte';
  import { wallWords } from './filters';
  import Unread from '../../lib/ui/Unread.svelte';

  interface Props {
    shelf: ShelfKind;
  }
  let { shelf }: Props = $props();
  const what = $derived(
    shelf === 'films' ? ({ name: 'Movies', all: 'moviesAll' } as const) : ({ name: 'Shows', all: 'showsAll' } as const),
  );

  const shelves = $derived(data.shelves(shelf));
  /** The first page of everything: its total and genres stand above the shelves, and the wall opens with it at once. */
  const first = $derived(data.browse(shelf, { limit: 60 }));
  const total = $derived(first.data?.total);
  const link = (query: Record<string, string | number | boolean>) => router.href(what.all, {}, query);
  const loading = $derived(session.boot?.catalog.state === 'loading');
  /** No shelf says nothing about how much there is: only the count does, and only once both have been answered. */
  const bare = $derived(shelves.data?.length === 0);
  const zero = $derived(bare && nothing(shelves) === 'none' && nothing(first) === 'none' && total === 0);
  const failed = $derived(
    shelves.data?.length
      ? undefined
      : (!shelves.confirmed && shelves.error) || (!first.confirmed && first.error) || undefined,
  );

  const ways = $derived([
    { value: 'all', label: 'Everything', count: total, href: router.href(what.all) },
    { value: 'unseen', label: 'Unwatched', href: link({ unseen: true }) },
    { value: 'house', label: 'Saved on server', icon: 'inHouse' as const, href: link({ house: true }) },
    ...(shelf === 'films' ? [{ value: 'uhd', label: '4K', href: link({ uhd: true }) }] : []),
    ...(first.data?.genres ?? [])
      .slice(0, 12)
      .map((g) => ({ value: g.id, label: g.name, href: link({ genre: g.id }) })),
  ]);
</script>

<BrowseSwitch {shelf} />
<div class="ways">
  {#if first.data}<Chips label="Browse by" chips={ways} value={undefined} />
  {:else if !first.error}<Skeleton kind="cell" w="22rem" h="2.125rem" />
  {:else if !failed}
    <Unread
      title="Couldn't load the ways to browse"
      why={first.error.message}
      busy={first.busy}
      again={() => first.refresh()}
    />
  {/if}
</div>

{#if shelves.data?.length || (bare && total)}
  <div class="rows">
    {#each shelves.data ?? [] as row, i (row.id)}
      <CardShelf {row} first={i === 0} eager={i < 2} scale={i === 0 && look.frame === 'desktop' ? 1.3 : 1} />
    {/each}
  </div>
  <p class={['end', { alone: bare }]}>
    <Button href={router.href(what.all)}>
      {total
        ? `See all ${wallWords(shelf, total, { sort: 'new' }, {}, session.prefs.follow === 'spoken' ? session.prefs.languages : [])}`
        : 'See everything'}
    </Button>
  </p>
{:else if zero}
  <EmptyState
    title={loading ? `Loading ${what.name.toLowerCase()}` : `No ${what.name.toLowerCase()} found`}
    say={loading
      ? 'Movies and shows are still loading. They appear here as they arrive.'
      : 'Try showing all languages or check your profile settings.'}
    icon={shelf === 'films' ? 'movies' : 'shows'}
  >
    <Button kind="primary" href={link({ lang: 'any' })}>Show all languages</Button>
  </EmptyState>
{:else if failed}
  <EmptyState title="Couldn't load {what.name.toLowerCase()}" say={failed.message} icon="refresh">
    <Button kind="primary" onclick={() => (void shelves.refresh(), void first.refresh())}>Try again</Button>
  </EmptyState>
{:else}
  <div class="rows" aria-busy="true">
    {#each [1.3, 1, 1] as s, i (i)}
      <div>
        <p class="t-head"><Skeleton w="11rem" /></p>
        <div class="wait">
          {#each { length: 9 } as _, n (n)}<Skeleton
              kind="tube"
              w="{(look.frame === 'phone' ? 7.25 : 10.5) * (look.frame === 'desktop' ? s : 1)}rem"
              ratio="2 / 3"
            />{/each}
        </div>
      </div>
    {/each}
  </div>
{/if}
<span class="vh" role="status">{total ? `${count(total)} ${what.name.toLowerCase()}` : ''}</span>

<style>
  .ways {
    min-height: 2.625rem;
    margin: var(--s12) 0 var(--s24);
  }
  .rows {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s32);
  }
  .end {
    margin-top: var(--s48);
  }
  .end.alone {
    margin-top: 0;
  }
  .wait {
    display: flex;
    gap: var(--s16);
    margin-top: var(--s12);
    overflow: hidden;
  }
  .wait > :global(*) {
    flex: none;
  }
</style>
