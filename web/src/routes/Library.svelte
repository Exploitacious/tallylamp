<script lang="ts">
  import { onMount } from 'svelte';
  import { data } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import '../lib/focus/hand-on';
  import { outrun } from '../lib/format/onair';
  import { look } from '../lib/look.svelte';
  import { Button, EmptyState, Icon, Skeleton, Tabs } from '../lib/ui';
  import { router } from '../router';
  import Continue from './library/Continue.svelte';
  import Favorites from './library/Favorites.svelte';
  import History from './library/History.svelte';
  import Overview from './library/Overview.svelte';
  import { PLACES } from './library/places';
  import Posters from './library/Posters.svelte';
  import Recordings from './library/Recordings.svelte';
  import Shows from './library/Shows.svelte';
  import Teams from './library/Teams.svelte';
  import Watchlist from './library/Watchlist.svelte';

  /** What a person keeps. Every part is one press from here, on a wide screen in the rail and on a phone behind its door. */
  const answer = data.library();
  const l = $derived(answer.data);
  const tab = $derived(router.match?.name === 'library' ? (router.match.params.tab ?? '') : '');
  const place = $derived(PLACES.find((p) => p.id === tab));
  const href = (id?: string) => router.href('library', { tab: id });
  $effect(() => {
    router.title = place?.name ?? 'Library';
  });
  // A program ended on a channel that is shown here.
  $effect(() => {
    if (l && document.visibilityState === 'visible' && outrun(l.favorites, clock.minute)) void answer.refresh();
  });
  onMount(() => {
    if (tab && !place) router.go(href(), { replace: true }); // an address from another time
  });
  /** Where the list of places scrolls by itself, the one that is open is in sight. */
  const reveal = (rail: HTMLElement) => {
    void place?.id;
    const on = rail.querySelector<HTMLElement>('[aria-current]');
    if (on) rail.scrollTop = on.offsetTop - (rail.clientHeight - on.offsetHeight) / 2;
  };
  /** On a phone the parts are above each other's heads: the one that is open is in sight. */
  const center = (el: Element) => {
    const row = el.querySelector<HTMLElement>('.tabs');
    const on = row?.querySelector<HTMLElement>('[aria-current]');
    if (row && on) row.scrollLeft = on.offsetLeft - (row.clientWidth - on.offsetWidth) / 2;
  };
</script>

<div class={['library', look.frame]}>
  {#if look.frame !== 'phone'}
    <nav class="rail" aria-label="Library" data-nav="list" data-enter="current" data-fixed {@attach reveal}>
      <a class="t-label" href={href()} aria-current={place ? undefined : 'page'} data-autofocus={!place || undefined}>
        <Icon name="library" size={1.25} /><span class="cut">Everything</span>
      </a>
      {#each PLACES as p (p.id)}
        <a
          class="t-label"
          href={href(p.id)}
          aria-current={place?.id === p.id ? 'page' : undefined}
          data-autofocus={place?.id === p.id || undefined}
        >
          <Icon name={p.icon} size={1.25} /><span class="cut">{p.name}</span>
          {#if p.count && l && p.count(l)}<span class="n t-small num">{p.count(l)}</span>{/if}
        </a>
      {/each}
    </nav>
  {:else if place}
    <div class="tabs-box" {@attach center}>
      <Tabs
        label="Library"
        value={place.id}
        tabs={PLACES.map((p) => ({ value: p.id, label: p.name, href: href(p.id) }))}
      />
    </div>
  {/if}

  <!-- A column of its own for the arrows, as in Settings: Up from a row finds the buttons above it, not the places beside it. -->
  <div class="part" data-nav={look.tv ? 'column' : undefined}>
    {#if place?.id === 'history'}
      <History />
    {:else if l}
      {#if !place}<Overview library={l} />
      {:else if place.id === 'continue'}<Continue cards={l.continue} />
      {:else if place.id === 'favorites'}<Favorites library={l} />
      {:else if place.id === 'shows'}<Shows cards={l.shows} />
      {:else if place.id === 'recordings'}<Recordings recordings={l.recordings} />
      {:else if place.id === 'teams'}<Teams teams={l.teams} />
      {:else if place.id === 'watchlist'}<Watchlist cards={l.watchlist} programs={l.programs} />
      {:else}
        <Posters
          title="Saved on server"
          name="in-house"
          cards={l.inHouse}
          about="These play right away, on any number of devices, without using your provider connection."
          empty={{
            title: 'No videos saved on the server',
            say: 'Movies you watch are kept here for a while and play without using your provider connection.',
            icon: 'inHouse',
          }}
        />
      {/if}
    {:else if answer.error}
      <EmptyState title="Couldn't load your library" say={answer.error.message} icon="refresh">
        <Button kind="primary" busy={answer.busy} onclick={() => void answer.refresh()}>Try again</Button>
      </EmptyState>
    {:else}
      <p class="t-title"><Skeleton w="14rem" /></p>
      <div class="wait">
        {#each [0, 1, 2, 3, 4, 5, 6, 7] as i (i)}<Skeleton kind="tube" ratio="16 / 9" />{/each}
      </div>
    {/if}
  </div>
</div>

<style>
  .desktop,
  .tv {
    display: grid;
    grid-template-columns: 13rem minmax(0, 1fr);
    gap: var(--s32);
    align-items: start;
  }
  /* Read from across the room the names are larger beside the rem (tokens.css), and "Continue watching" keeps its line. */
  .tv {
    grid-template-columns: 17rem minmax(0, 1fr);
  }
  /* Taller than the window at large text, it scrolls by itself: stuck to the top, its last places never came into sight. */
  .rail {
    position: sticky;
    top: calc(var(--bar) + var(--s16) - 0.5rem);
    display: grid;
    gap: 0.125rem;
    max-height: calc(100vh - var(--bar) - var(--s32));
    /* Room for the focus ring, so that the edge does not cut it. */
    margin: -0.5rem;
    margin-left: calc(-0.5rem - var(--s12));
    padding: 0.5rem;
    overflow: auto;
    scrollbar-width: thin;
  }
  .rail a {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 2.5rem;
    padding: 0 var(--s12);
    border-radius: var(--round);
    color: var(--ink-2);
  }
  .rail .cut {
    flex: 1;
  }
  .rail a:hover,
  .rail a[aria-current] {
    color: var(--ink-1);
  }
  .rail a[aria-current] {
    background: var(--glass-2);
  }
  .n {
    color: var(--ink-3);
  }
  .part {
    min-width: 0;
  }
  /* A shelf runs to the edge of the window on the right only: the rail is on its left. */
  :is(.desktop, .tv) .part :global(.row[data-nav='row']) {
    margin-left: calc(-1 * var(--s8));
    padding-left: var(--s8);
  }
  .tabs-box {
    margin: calc(-1 * var(--s16)) 0 var(--s12);
  }
  .wait {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
    gap: var(--s16);
    margin-top: var(--s16);
  }
</style>
