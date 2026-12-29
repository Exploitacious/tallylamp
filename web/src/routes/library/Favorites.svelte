<script lang="ts">
  import { starHint } from '../../lib/look.svelte';
  import { onMount } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api, data, invalidate, marks, notices, resource, type Card, type Library, type Scope } from '../../lib/api';
  import { STALE } from '../../lib/api/stores.svelte';
  import { clock } from '../../lib/clock.svelte';
  import { keys } from '../../lib/focus';
  import { many } from '../../lib/format/words';
  import { editList, removeList } from '../../lib/api/acts';
  import { takeBack, tell, unmark } from '../../lib/api/turns';
  import { lists } from '../../lib/lists.svelte';
  import { finder } from '../../lib/search/finder.svelte';
  import { Button, EmptyState, Icon, IconButton, menu, Skeleton, type MenuItems } from '../../lib/ui';
  import { router } from '../../router';
  import Head from './Head.svelte';
  import { around, moveTo, putBack, toTop } from './order';
  import Order from './Order.svelte';
  import { later } from '../../lib/api/later';

  let { library }: { library: Library } = $props();

  const own = $derived(library.lists.filter((l) => !marks.gone(`list/${l.id}`)));
  const asked = $derived(router.match?.query.get('list') ?? '');
  /** Favorites when there is no list, or one that is gone. */
  const list = $derived(own.find((l) => l.id === asked));

  // ---- the channels of a list: the guide knows what is on them ----

  const PAGE = 100;
  async function channels(scope: string, signal?: AbortSignal): Promise<Card[]> {
    const out: Card[] = [];
    for (let total = 1; out.length < total;) {
      const w = await api.guide({ scope, offset: out.length, limit: PAGE, from: clock.now(), hours: 3 }, { signal });
      total = w.total;
      if (!w.channels.length) break;
      out.push(...w.channels.map((c, i) => cardOf(c, w.rows[i] ?? [])));
    }
    return out;
  }
  function cardOf(c: import('../../lib/api').GuideChannel, row: import('../../lib/api').model.Program[]): Card {
    const now = clock.now();
    const at = row.findIndex((p) => p.s <= now && p.e > now);
    const p = row[at];
    return {
      key: c.key,
      kind: 'channel',
      title: c.name,
      number: c.number,
      hue: c.hue,
      play: { key: c.key },
      ...(c.logo ? { logo: c.logo } : {}),
      ...(c.plate ? { plate: c.plate } : {}),
      ...(c.fav ? { fav: true } : {}),
      ...(p ? { on: { title: p.t, start: p.s, stop: p.e, ...(row[at + 1] ? { next: row[at + 1]!.t } : {}) } } : {}),
    };
  }
  const favorites = $derived(
    library.favorites.filter((c) => marks.fav({ key: c.key, fav: true }) && !marks.hidden(c.key)),
  );
  const answer = $derived(
    list && resource(`guide/cards/${list.id}`, (o) => channels(list.id, o.signal), { keep: 'later', fresh: 60_000 }),
  );
  const cards = $derived.by((): Card[] | undefined => {
    if (!list) return favorites;
    const by = new Map(answer?.data?.map((c) => [c.key, c]));
    if (!answer?.data) return undefined;
    // The list says who is on it and in what order, at once; the guide only knows them a moment later.
    return (list.keys ?? [...by.keys()]).flatMap((k) => by.get(k) ?? []);
  });

  // ---- changes ----

  async function order(list: Scope | undefined, seen: string[]) {
    if (list) {
      // Only the order was changed: it is laid over the list as it is by then, so that what another screen added stays,
      // and what one took off is not put back.
      await editList(list, ({ keys = [] }) => ({
        keys: around(
          keys,
          seen.filter((k) => keys.includes(k)),
        ),
      }));
      return;
    }
    const all = around(
      library.favorites.map((c) => c.key),
      seen,
    );
    const at = new Map(all.map((k, i) => [k, i]));
    data.library().patch((l) => ({
      ...l,
      favorites: [...l.favorites].sort((a, b) => (at.get(a.key) ?? 0) - (at.get(b.key) ?? 0)),
    }));
    try {
      await later.orderFavorites(all);
      invalidate('library', 'home', 'guide');
    } catch (err) {
      notices.fail(err);
      invalidate('library');
    }
  }
  async function takeOff(list: Scope | undefined, gone: string[], what: string) {
    if (list) {
      const had = list.keys ?? [];
      const from: Scope = list;
      // Of these channels and no others: what was said of another press on the list, with its Undo, stays.
      const about = gone.map((k) => `list/${from.id}/${k}`);
      const off = () => editList(from, (l) => ({ keys: (l.keys ?? []).filter((k) => !gone.includes(k)) }), about);
      const back = () => editList(from, (l) => ({ keys: putBack(l.keys ?? [], gone, had) }), about);
      if (await off())
        notices.say(`Removed ${what} from ${from.name}.`, {
          about,
          action: { label: 'Undo', run: () => void back() },
        });
      return;
    }
    // Gone at once, said when the server has all of them. When it refuses one, the others come back: a press that failed
    // has changed nothing.
    const presses = await Promise.all(gone.map((k) => unmark('fav', k)));
    /** Newest first: each goes back to the place it had when it was taken. */
    const back = async () => {
      for (let i = gone.length - 1; i >= 0; i--) {
        const press = presses[i];
        if (press) await takeBack(press, [{ mark: 'fav', key: gone[i]!, back: true }], STALE['favorites']!);
      }
    };
    if (presses.some((p) => !p)) return void back();
    const about = gone.map((k) => `fav/${k}`);
    tell(`Removed ${what} from Favorites.`, () => void back(), about);
  }

  // ---- several at once ----

  let choosing = $state(false);
  const chosen = new SvelteSet<string>();
  const seen = $derived((cards ?? []).map((c) => c.key));
  /** Those chosen that are still here: one taken off elsewhere is neither counted nor touched. */
  const picked = $derived(seen.filter((k) => chosen.has(k)));
  const count = $derived(picked.length);
  const what = $derived(count === 1 ? cards!.find((c) => c.key === picked[0])!.title : many(count, 'channel'));
  function stop() {
    choosing = false;
    chosen.clear();
  }
  // Another list on screen, by a press or because this one is gone: what was chosen was chosen on that one.
  const shownId = $derived(list?.id);
  $effect(() => {
    void [asked, shownId];
    return stop;
  });
  onMount(() => keys.bind('global', { back: () => (choosing && router.layers === 0 ? stop() : false) }));

  /** This one channel, moved in the order as it is when pressed: what was moved elsewhere meanwhile stays moved. */
  function move(on: Scope | undefined, key: string, to: (at: number) => number) {
    const at = seen.indexOf(key);
    void order(on, moveTo(seen, at, to(at)));
  }
  function menuFor(c: Card): MenuItems {
    const i = seen.indexOf(c.key);
    const on = list;
    const moved = () =>
      list?.id === on?.id && seen.includes(c.key)
        ? undefined
        : `${c.title} is not on ${on?.name ?? 'Favorites'} anymore.`;
    return [
      i > 0 && { label: 'Move to top', icon: 'toTop', moved, run: () => move(on, c.key, () => 0) },
      i > 0 && { label: 'Move up', icon: 'up', moved, run: () => move(on, c.key, (at) => at - 1) },
      i < seen.length - 1 && { label: 'Move down', icon: 'down', moved, run: () => move(on, c.key, (at) => at + 1) },
      on && { label: `Remove from ${on.name}`, icon: 'close', moved, run: () => void takeOff(on, [c.key], c.title) },
      {
        label: 'Select multiple',
        icon: 'check',
        run: () => {
          choosing = true;
          chosen.add(c.key);
        },
      },
    ];
  }
  const href = (id?: string) => router.href('library', { tab: 'favorites' }, { list: id });
  const listMenu = (l: Scope): MenuItems => {
    // Deleted elsewhere, the page shows Favorites again, and neither line has anything left to do.
    const moved = () => (list?.id === l.id ? undefined : `${l.name} was deleted meanwhile.`);
    return [
      { label: 'Rename', icon: 'edit', moved, run: () => (lists.naming = l) },
      { label: 'Delete list', icon: 'trash', moved, run: () => (removeList(l), router.go(href(), { replace: true })) },
    ];
  };
</script>

<Head title="Favorites">
  {#if list}
    <IconButton
      icon="more"
      label="More for the list {list.name}"
      onclick={(e) => menu.open(listMenu(list), { at: e.currentTarget, title: list.name })}
    />
  {/if}
  {#if cards && cards.length > 1 && !choosing}
    <Button size="s" icon="check" onclick={() => (choosing = true)}>Select multiple</Button>
  {/if}
</Head>

{#if choosing}
  <!-- In reach wherever the list is scrolled to. -->
  <div class="bar" role="toolbar" aria-label="Selected channels" data-nav="row">
    <span class="t-label num cut">{count ? `${many(count, 'channel')} selected` : 'Select channels'}</span>
    <span class="acts">
      <Button size="s" disabled={!count} icon="toTop" onclick={() => (void order(list, toTop(seen, chosen)), stop())}>
        Move to top
      </Button>
      <Button size="s" disabled={!count} icon="channels" onclick={() => lists.add(picked, what)}>Add to list</Button>
      <Button size="s" disabled={!count} icon="close" onclick={() => (void takeOff(list, picked, what), stop())}>
        Remove
      </Button>
    </span>
    <span class="end">
      {#if count < seen.length}
        <Button size="s" kind="quiet" onclick={() => seen.forEach((k) => chosen.add(k))}>Select all</Button>
      {/if}
      <Button size="s" kind="primary" onclick={stop}>Done</Button>
    </span>
  </div>
{/if}

<nav class="which" aria-label="Lists" data-nav="row" data-enter="current">
  <a class="t-label" href={href()} aria-current={list ? undefined : 'page'}>
    <Icon name="starOn" size={1} />Favorites<span class="n t-small num">{favorites.length}</span>
  </a>
  {#each own as l (l.id)}
    <a class="t-label" href={href(l.id)} aria-current={list?.id === l.id ? 'page' : undefined}>
      <span class="cut">{l.name}</span>
      <span class="n t-small num">{l.id === list?.id && cards ? cards.length : l.count}</span>
    </a>
  {/each}
  <button type="button" class="t-label" onclick={() => (lists.adding = { keys: [], what: '' })}>
    <Icon name="plus" size={1} />New channel list
  </button>
</nav>

{#if !cards}
  {#if answer?.error}
    <EmptyState title="Couldn't load this list" say={answer.error.message} icon="refresh">
      <Button kind="primary" onclick={() => void answer.refresh()}>Try again</Button>
    </EmptyState>
  {:else}
    <div class="wait">
      {#each [0, 1, 2, 3] as i (i)}<Skeleton kind="cell" h="3.5rem" />{/each}
    </div>
  {/if}
{:else if cards.length}
  <Order
    {cards}
    label={list?.name ?? 'Favorites'}
    onorder={(k) => void order(list, k)}
    {menuFor}
    bind:choosing
    {chosen}
  />
{:else if list}
  <EmptyState title="{list.name} is empty" say="Open a channel's menu and choose Add to list." icon="channels">
    <Button kind="primary" icon="search" onclick={() => finder.show()}>Find a channel</Button>
    <Button href={router.href('guide')}>Open the guide</Button>
  </EmptyState>
{:else}
  <EmptyState
    title="No favorite channels"
    say="{starHint()}. Favorites are at the top of the guide and on Home."
    icon="star"
  >
    <Button kind="primary" icon="search" onclick={() => finder.show()}>Find a channel</Button>
    <Button href={router.href('guide')}>Open the guide</Button>
  </EmptyState>
{/if}

<style>
  .bar {
    position: sticky;
    top: calc(var(--bar) + var(--s8));
    z-index: 5;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8) var(--s12);
    max-width: 52rem;
    margin: 0 0 var(--s12) calc(-1 * var(--s8));
    padding: var(--s8) var(--s8) var(--s8) var(--s16);
    border-radius: var(--round);
    background: var(--glass-1);
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
  }
  .acts,
  .end {
    display: flex;
    gap: var(--s8);
  }
  .end {
    margin-left: auto;
  }
  .which {
    display: flex;
    gap: 0.375rem;
    margin: 0 calc(-1 * var(--gutter)) var(--s12) 0;
    padding: var(--s4) 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .which > :is(a, button) {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 0.4375rem;
    max-width: 16rem;
    min-height: calc(var(--control) - 0.375rem);
    padding: 0 0.75rem;
    border-radius: var(--round);
    background: var(--glass-2);
  }
  .which > button {
    background: none;
    color: var(--ink-2);
  }
  .which > :is(a, button):hover {
    background: var(--glass-3);
  }
  .which > a[aria-current] {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .n {
    color: var(--ink-2);
  }
  [aria-current] .n {
    color: inherit;
    opacity: 0.7;
  }
  .wait {
    display: grid;
    gap: var(--s12);
    max-width: 52rem;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .bar {
      position: fixed;
      inset: auto 0 calc(var(--tabs) + var(--dock));
      z-index: 28;
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      max-width: none;
      margin: 0;
      padding: var(--s12) var(--gutter);
      border-radius: 0;
      box-shadow: 0 -1px var(--line-1);
    }
    :global(:root:not([data-tv])) .acts {
      grid-row: 2;
      grid-column: 1 / -1;
    }
    :global(:root:not([data-tv])) .acts > :global(*) {
      flex: 1;
    }
    :global(:root:not([data-tv])) .which {
      margin-left: calc(-1 * var(--gutter));
      padding-inline: var(--gutter);
    }
  }
  /*
   * Large text on a phone: fixed to the foot, this would cover the channels it is about. It stands above them and goes with
   * the page, and what does not fit beside each other takes another line.
   */
  @media (max-width: 18rem) {
    :global(:root:not([data-tv])) .bar {
      position: static;
      display: flex;
      margin-bottom: var(--s12);
      padding: var(--s12) var(--s8);
      border-radius: var(--round);
    }
    .bar > .cut {
      white-space: normal;
    }
    .acts,
    .end {
      flex-wrap: wrap;
    }
  }
</style>
