<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { data, house, marks, session, type Card, type Home, type Row } from '../lib/api';
  import { look, starHint } from '../lib/look.svelte';
  import { clock } from '../lib/clock.svelte';
  import { outrun } from '../lib/format/onair';
  import { ago, midway } from '../lib/format/time';
  import { recover } from '../lib/focus';
  import { afterFrame } from '../lib/quiet';
  import { Button, CardShelf, EmptyState, Skeleton } from '../lib/ui';
  import Lead from './home/Lead.svelte';
  import { current, leadOf, steady } from './home/settle';
  import { router } from '../router';

  const answer = data.home();
  let shown = $state.raw<Home | undefined>(answer.peek());
  /** Somebody has started using the page: from now on nothing on it moves. */
  let touched = false;
  let page = $state<HTMLElement>();
  let from = answer.peek();

  const less = (key: string) => marks.taste({ key }) === 'less';
  const gone = (key: string) => marks.removed(key) || marks.hidden(key) || less(key);
  /** A card somebody has taken away, or whose film or show they have said no to. */
  const away = (c: Card) => gone(c.key) || (!!c.about && less(c.about));
  /** Something to join that is not on anymore. */
  const over = (h: Home) => h.lead?.action === 'Join' && house.line.card?.key !== h.lead.card.key;

  $effect(() => {
    const fresh = answer.data;
    if (!fresh || fresh === from) return;
    from = fresh;
    untrack(() => {
      // A card or a whole row may go from under the focus: see recover.
      if (page?.contains(document.activeElement)) void tick().then(recover);
      shown = touched && shown ? steady(shown, fresh, over(shown), clock.now(), away) : fresh;
    });
  });
  // Who has the line decides what leads.
  let line: string | undefined;
  $effect(() => {
    const is = `${house.line.state} ${house.line.card?.key ?? ''}`;
    if (line !== undefined && line !== is) void answer.refresh();
    line = is;
  });
  // A program ended: what is on now is a question for the server.
  $effect(() => {
    const now = clock.minute;
    if (
      document.visibilityState === 'visible' &&
      outrun(
        untrack(() => shown?.rows ?? []).flatMap((r) => r.cards),
        now,
      )
    )
      void answer.refresh();
    untrack(() => {
      const left = shown && current(shown, now);
      if (left === shown) return;
      if (page?.contains(document.activeElement)) void tick().then(recover);
      shown = left;
    });
  });
  onMount(() => {
    // On the page itself: a press on the small player or a key for search says nothing about the rows.
    const touch = (e: Event) => {
      if (page?.contains(e.target as Node)) touched = true;
    };
    let left = 0;
    const seen = () => {
      if (document.visibilityState !== 'visible') left = Date.now();
      else if (Date.now() - left > 5 * 60_000) {
        touched = false; // back after a while: a new look at the page
        void answer.warm();
      }
    };
    for (const e of ['keydown', 'pointerdown', 'wheel'] as const) addEventListener(e, touch, { passive: true });
    document.addEventListener('visibilitychange', seen);
    return () => {
      for (const e of ['keydown', 'pointerdown', 'wheel'] as const) removeEventListener(e, touch);
      document.removeEventListener('visibilitychange', seen);
    };
  });

  /** What the house is doing is worth words here. Loaded when it is. */
  const wordy = $derived.by(() => {
    const l = house.line;
    return !!(l.taken || l.unnamed || (look.frame === 'phone' && l.state === 'busy'));
  });
  let HouseLine = $state.raw<typeof import('./home/HouseLine.svelte').default>();
  $effect(() => {
    if (wordy) void import('./home/HouseLine.svelte').then((m) => (HouseLine = m.default)).catch(() => undefined);
  });
  const lead = $derived(shown && leadOf(shown, gone));
  /** What leads is not said twice in the row right under it. */
  const rows = $derived(
    (shown?.rows ?? []).flatMap((r): Row[] => {
      const cards = r.cards.filter((c) => !away(c) && !(r.id === 'continue' && c.key === lead?.card.key));
      return cards.length ? [{ ...r, cards }] : [];
    }),
  );
  /**
   * The top of the page first, the rows below it once that is on screen; on a weak screen the top is what leads. Somebody who comes back
   * to a place further down gets all of it at once, or there would be no such place to come back to.
   */
  const deep = router.remember('deep', () => scrollY > 0);
  let most = $state(deep ? Infinity : look.lean && answer.peek()?.lead ? 0 : 1);
  onMount(() => (deep ? undefined : afterFrame(() => (most = Infinity))));
  /** With little to go by, Home asks what they like. It comes when it is ready, and not into a page somebody is using. */
  let Ask = $state.raw<typeof import('./home/Ask.svelte').default>();
  let looked = false;
  $effect(() => {
    if (!shown?.ask || looked) return;
    looked = true;
    afterFrame(
      () =>
        void import('./home/Ask.svelte')
          .then(async (m) => ((await m.wanted()) && !touched ? (Ask = m.default) : undefined))
          .catch(() => undefined), // it is only an offer
    );
  });
  /** Under what they were watching, never above it. */
  const spot = $derived(rows.some((r) => r.id === 'continue') ? 'continue' : rows[0]?.id);
  const lists = $derived(session.boot?.catalog);
  /** Lists older than a day are worth a sentence; a refresh that failed once is not. */
  const old = $derived(lists?.state === 'stale' && clock.minute - lists.updated > 86_400 ? lists : undefined);
  const teach = (r: Row) => (r.id === 'favorites' && !r.cards.some((c) => marks.fav(c)) ? starHint() : undefined);
  const loading = $derived(lists?.state === 'loading');
</script>

<h1 class="vh">Home</h1>
<div class={['home', { more: rows.length > most }]} bind:this={page}>
  {#if shown && (lead || rows.length)}
    {#if wordy && HouseLine}<HouseLine lead={lead?.card.key} />{/if}
    {#if lead}<Lead {lead} />{/if}
    {#if old}
      <p class="t-small ink-2">
        Channels and movies were last refreshed {midway(ago(old.updated, clock.minute))}. Newer ones may be missing.
      </p>
    {/if}
    {#each rows.slice(0, most) as row, i (row.id)}
      <CardShelf {row} first={i === 0} eager={i < 2} note={teach(row)} />
      {#if Ask && row.id === spot}<Ask />{/if}
    {/each}
  {:else if shown && answer.confirmed}
    <!-- Lists that are on their way explain an empty page; lists that are here leave it to what this person may see. -->
    <EmptyState
      title={loading ? 'Loading channels' : 'Nothing to show yet'}
      say={lists?.problem ??
        (loading
          ? 'Channels and movies appear here as they load from your provider.'
          : 'Nothing here matches your profile. Look through all channels, or check your languages.')}
    >
      {#if !loading}
        <Button kind="primary" href={router.href('guide', { scope: 'all' })}>Browse all channels</Button>
        <Button href={router.href('settings', { section: 'you' }, { at: 'languages' })}>Check languages</Button>
      {/if}
    </EmptyState>
  {:else if answer.error}
    <EmptyState title="Couldn't load Home" say={answer.error.message} icon="refresh">
      <Button kind="primary" busy={answer.busy} onclick={() => void answer.refresh()}>Try again</Button>
    </EmptyState>
  {:else}
    <div class="stage"><Skeleton kind="tube" h="100%" /></div>
    {#each [0, 1] as i (i)}
      <div>
        <p class="t-head head"><Skeleton w="12rem" /></p>
        <div class="wait">
          {#each [0, 1, 2, 3, 4, 5, 6] as n (n)}<Skeleton kind="tube" w="14.75rem" h="8.25rem" />{/each}
        </div>
      </div>
    {/each}
  {/if}
</div>

<style>
  .home {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s32);
  }
  /* Longer than the window from the start: a scroll bar that comes later would push everything aside. */
  .more {
    min-height: 100vh;
  }
  .stage {
    height: min(26.25rem, 54vh);
    min-height: 21.5rem;
  }
  .head {
    min-height: 2rem;
  }
  .wait {
    display: flex;
    gap: var(--s12);
    margin-top: 0.875rem;
    overflow: hidden;
  }
  .wait > :global(*) {
    flex: none;
  }
  @media (max-width: 699px) {
    .home {
      gap: var(--s24);
    }
    :global(:root:not([data-tv])) .stage {
      height: 25.5rem;
    }
  }
</style>
