<script lang="ts">
  import { untrack } from 'svelte';
  import { play, playCard } from '../../lib/actions';
  import { cardMenu } from '../../lib/menus';
  import { ApiError, invalidate, keepsItself, marks, notices, session, type HistoryItem } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { remove } from '../../lib/api/turns';
  import { clock } from '../../lib/clock.svelte';
  import { atClock } from '../../lib/format/before';
  import { clockTime, left, span } from '../../lib/format/time';
  import { calledOf, episodeCode, hourOf } from '../../lib/format/words';
  import { Button, EmptyState, IconButton, RowCard, Sheet, Skeleton, Switch, type MenuItems } from '../../lib/ui';
  import { byDay, lastWeek, weekIsShort } from './days';
  import Head from './Head.svelte';
  import { later, laterData } from '../../lib/api/later';

  /** This person's choice: leave out what can't be played. The hours of the week count all of it either way. */
  const only = $derived(!!session.prefs.historyPlayable);
  const newest = $derived(laterData.history(only ? 1 : 0));
  const unfiltered = $derived(only ? laterData.history(0) : newest);
  /** Everything older than the newest page. */
  let older = $state.raw<HistoryItem[]>([]);
  let more = $state<boolean>();
  let busy = $state(false);
  let problem = $state.raw<ApiError>();
  let sure = $state(false);

  /** Counted up when `older` is another list: an answer still on its way belongs to the one before. */
  let run = 0;
  $effect(() => {
    void only; // another list: what was older belongs to the other one
    untrack(() => {
      run++;
      older = [];
      more = undefined;
    });
  });
  const all = $derived.by(() => {
    const first = newest.data?.items ?? [];
    const end = first[first.length - 1]?.at ?? Infinity;
    return [...first, ...older.filter((h) => h.at < end)].filter((h) => !marks.gone(`history/${h.id}`));
  });
  const goesOn = $derived(more ?? newest.data?.more ?? false);
  const now = $derived(clock.minute);
  const days = $derived(byDay(all, now));
  const counted = $derived(only ? (unfiltered.data?.items ?? []).filter((h) => !marks.gone(`history/${h.id}`)) : all);
  const week = $derived(lastWeek(counted, now));
  const most = $derived(Math.max(...week.days.map((d) => d.secs), 1));
  const h24 = $derived(session.prefs.clock24);

  async function read(): Promise<void> {
    if (busy || !goesOn) return;
    const end = older[older.length - 1] ?? newest.data?.items[newest.data.items.length - 1];
    if (!end) return;
    busy = true;
    problem = undefined;
    const mine = run;
    try {
      const h = await later.history(end.at, undefined, only ? 1 : 0);
      if (mine === run) {
        older = [...older, ...h.items];
        more = h.more;
      }
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      problem = err;
    } finally {
      busy = false;
    }
  }
  /**
   * The older pages are kept here, so here is where they are read again when the history changed: as far back as they went,
   * taking their place all at once.
   */
  async function reread(): Promise<void> {
    const last = older[older.length - 1]?.at;
    if (last === undefined) return;
    const mine = ++run;
    try {
      let from = (await newest.refresh())?.items.at(-1)?.at;
      const got: HistoryItem[] = [];
      let on: boolean | undefined;
      while (from !== undefined && from > last) {
        const h = await later.history(from, undefined, only ? 1 : 0);
        got.push(...h.items);
        on = h.more;
        from = h.more ? h.items.at(-1)?.at : undefined;
      }
      if (mine !== run) return;
      older = got;
      more = on;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      problem = err;
    }
  }
  $effect(() =>
    keepsItself(
      'history',
      () => void reread(),
      (only) => (!only || only({ key: 'history', watched: true, peek: () => older })) && (older = []),
    ),
  );
  // The week is only told when all of it is here.
  $effect(() => {
    if (!only && weekIsShort(all, goesOn, now) && !busy && !problem) untrack(() => void read());
  });
  const whole = $derived(!weekIsShort(counted, only ? (unfiltered.data?.more ?? true) : goesOn, now));

  /** The end of the page asks for the next one. */
  const near = (el: Element) => {
    const watch = new IntersectionObserver(([e]) => e?.isIntersecting && void read(), { rootMargin: '600px 0px' });
    watch.observe(el);
    return () => watch.disconnect();
  };

  const recorded = (h: HistoryItem) => {
    const at = hourOf(h.card, clock.minute, h24);
    return at ? `Recorded ${atClock(at)}` : '';
  };
  const say = (h: HistoryItem) =>
    [
      h.then ?? '',
      recorded(h),
      h.card.kind === 'episode' ? episodeCode(h.card.key) : '',
      `${span(h.secs)}${h.where && h.where !== session.screen?.name ? ` on ${h.where}` : ''}`,
    ]
      .filter(Boolean)
      .join(', ');
  /** The channel as it is now, beside the program of then. */
  const live = (h: HistoryItem) => (h.replay ? 'Watch live' : 'Watch');
  const again = (h: HistoryItem) => {
    const p = h.card.progress;
    return p && p.dur > p.pos ? `Resume, ${left(p.dur - p.pos)}` : h.card.kind === 'channel' ? live(h) : 'Play again';
  };
  /** Everything a pointer can do on a row: a remote, and a finger that holds it, have only this. */
  const items = (h: HistoryItem): MenuItems => [
    !!h.replay && { label: 'Watch again', icon: 'restart', run: () => play(h.replay!, h.card) },
    h.replay ? null : undefined,
    ...cardMenu(h.card, live(h)),
    null,
    { label: 'Remove from history', icon: 'close', run: () => forget(h) },
  ];
  function forget(h: HistoryItem) {
    remove({
      id: `history/${h.id}`,
      say: `Removing ${calledOf(h.card, h24)} from your history.`,
      send: (o) => later.forgetHistory(h.id, o),
      stale: ['history'],
    });
  }
  async function clear() {
    sure = false;
    try {
      await later.forgetHistory();
      run++;
      older = [];
      more = false;
      newest.patch(() => ({ items: [], more: false }));
      unfiltered.patch(() => ({ items: [], more: false }));
      invalidate('history', 'home');
      notices.say('History cleared.', { kind: 'good', about: ['history'] });
    } catch (err) {
      notices.fail(err);
    }
  }
</script>

<Head title="History">
  {#if all.length}<Button size="s" onclick={() => (sure = true)}>Clear history</Button>{/if}
</Head>

<div class="only">
  <Switch
    checked={only}
    label="Show playable items only"
    note="Hides programs that can no longer be played."
    onchange={(v) => setPrefs({ historyPlayable: v })}
  />
</div>

{#if all.length}
  <section class="week" aria-label="Watched in the last seven days">
    <p class="total">
      <span class="t-title num">{whole ? (week.secs ? span(week.secs) : 'Nothing') : '...'}</span>
      <span class="t-small ink-2">watched in the last seven days</span>
    </p>
    <ol>
      {#each week.days as d, i (i)}
        <li title="{d.name}: {d.secs ? span(d.secs) : 'nothing'}">
          <span class="bar">
            <span class={{ today: i === 6 }} style:height="{d.secs ? Math.max(4, (d.secs / most) * 100) : 0}%"></span>
          </span>
          <!-- Two letters, or one where two would run into the next day's. -->
          <span class="day t-small ink-2" aria-hidden="true">{d.name[0]}<span>{d.name[1]}</span></span>
          <span class="vh">{d.name}, {d.secs ? span(d.secs) : 'nothing'}</span>
        </li>
      {/each}
    </ol>
  </section>
  <div class="days">
    {#each days as d (d.name)}
      <section aria-label={d.name}>
        <h2 class="t-head">{d.name}<span class="t-small ink-2 num">{span(d.secs)}</span></h2>
        <div class="rows" data-nav="list">
          {#each d.items as h (h.id)}
            <div class="line">
              <span class="time t-small ink-2 num">{clockTime(h.at, h24)}</span>
              <div class="card">
                <RowCard card={h.card} shape="wide" sub={say(h)} menu={() => items(h)}>
                  {#snippet trailing()}
                    <span class="tools">
                      {#if h.replay}<Button
                          size="s"
                          kind="quiet"
                          icon="restart"
                          tabindex={-1}
                          onclick={() => play(h.replay!, h.card)}
                        >
                          Watch again
                        </Button>{/if}
                      {#if h.replay}<span class="again">
                          <IconButton
                            icon="restart"
                            label="Watch again"
                            size="s"
                            tabindex={-1}
                            onclick={() => play(h.replay!, h.card)}
                          />
                        </span>{/if}
                      <Button size="s" kind="quiet" icon="play" tabindex={-1} onclick={() => playCard(h.card)}>
                        {again(h)}
                      </Button>
                      <IconButton
                        icon="close"
                        label="Remove {calledOf(h.card, h24)} from history"
                        size="s"
                        tabindex={-1}
                        onclick={() => forget(h)}
                      />
                    </span>
                  {/snippet}
                </RowCard>
              </div>
            </div>
          {/each}
        </div>
      </section>
    {/each}
  </div>
  {#if problem}
    <p class="end t-label">{problem.message} <Button size="s" onclick={() => void read()}>Try again</Button></p>
  {:else if goesOn}
    <div class="end" {@attach near}><Button size="s" {busy} onclick={() => void read()}>Show older</Button></div>
  {/if}
{:else if newest.data}
  <EmptyState
    title={only && unfiltered.data?.items.length ? 'Nothing here can be played anymore' : 'No viewing history'}
    say="Channels, movies and episodes you watch on any device are listed here by day."
    icon="clock"
  />
{:else if newest.error}
  <EmptyState title="Couldn't load your history" say={newest.error.message} icon="refresh">
    <Button kind="primary" onclick={() => void newest.refresh()}>Try again</Button>
  </EmptyState>
{:else}
  <div class="wait">
    {#each [0, 1, 2, 3, 4] as i (i)}<Skeleton kind="cell" h="3.5rem" />{/each}
  </div>
{/if}

<Sheet bind:open={sure} title="Clear your history?" size="s">
  <p class="t-body ink-2">This removes everything you watched, on every device. Items in Continue watching stay.</p>
  {#snippet actions()}
    <Button onclick={() => (sure = false)}>Cancel</Button>
    <Button kind="primary" onclick={() => void clear()}>Clear history</Button>
  {/snippet}
</Sheet>

<style>
  .only {
    max-width: 34rem;
    margin-bottom: var(--s16);
  }
  .week {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: var(--s16) var(--s32);
    max-width: 60rem;
    margin-bottom: var(--s32);
    padding: var(--s16) var(--s24);
    border-radius: var(--round);
    background: var(--glass-1);
  }
  .total {
    display: grid;
    gap: 0.125rem;
  }
  ol {
    display: flex;
    gap: clamp(var(--s4), 2vw, var(--s12));
    max-width: 100%;
  }
  /* On a small phone, or with large text, seven of them are wider than their card: they give way together. */
  ol li {
    display: grid;
    flex: 0 1 1.75rem;
    /* Said as well as the basis: a container's width does not come from what is in it. */
    width: 1.75rem;
    justify-items: center;
    gap: var(--s4);
    min-width: 0;
    container-type: inline-size;
  }
  @container (max-width: 1.3em) {
    .day > span {
      display: none;
    }
  }
  /* Large text on a phone: the week has the card from side to side. */
  @media (max-width: 18rem) {
    .week {
      padding-inline: var(--s8);
    }
    ol {
      gap: 0.125rem;
    }
  }
  .bar {
    display: flex;
    align-items: flex-end;
    width: 100%;
    height: 3.5rem;
    border-bottom: 1px solid var(--line-2);
  }
  .bar > span {
    width: 100%;
    border-radius: 2px 2px 0 0;
    background: var(--ink-3);
  }
  .bar > .today {
    background: var(--ink-1);
  }
  .days {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
    max-width: 60rem;
    container-type: inline-size;
  }
  h2 {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--s12);
    margin-bottom: var(--s4);
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--s4);
  }
  /* As wide as "12:24 AM" is in its own letters, which are larger on a TV. */
  .time {
    flex: none;
    width: 5.25em;
    white-space: nowrap;
  }
  .card {
    flex: 1;
    min-width: 0;
  }
  .tools {
    display: flex;
    align-items: center;
    flex: none;
    opacity: 0;
  }
  .tools:focus-within {
    opacity: 1;
  }
  /* Where there is no room or no pointer for the words, the way back to a program stays as its sign. */
  .again {
    display: none;
  }
  .end {
    display: flex;
    align-items: center;
    gap: var(--s12);
    padding-top: var(--s24);
  }
  .wait {
    display: grid;
    gap: var(--s12);
    max-width: 60rem;
  }
  @media (hover: hover) {
    .line:hover .tools {
      opacity: 1;
    }
  }
  @media (hover: none) {
    .tools {
      opacity: 1;
    }
    .tools > :global(.button) {
      display: none;
    }
    .again {
      display: contents;
    }
  }
  /* A narrow window has no room for words beside the name; the row's menu has the rest. */
  @media (max-width: 699px) {
    /* The time and the buttons get a line of their own, so that the channel and the program have the width. */
    .line {
      position: relative;
      display: block;
    }
    .time {
      display: flex;
      align-items: center;
      width: auto;
      min-height: var(--control);
      padding: 0 var(--s8);
    }
    .tools {
      position: absolute;
      top: 0;
      right: 0;
    }
    .card :global(.nr) {
      display: none;
    }
    .tools > :global(.button) {
      display: none;
    }
    .again {
      display: contents;
    }
  }
  /* The same where large text has made the column narrow, at whatever width of window. */
  @container (max-width: 30rem) {
    .line {
      position: relative;
      display: block;
    }
    .time {
      display: flex;
      align-items: center;
      width: auto;
      min-height: var(--control);
      padding: 0 var(--s8);
    }
    .tools {
      position: absolute;
      top: 0;
      right: 0;
    }
    .card :global(.nr),
    .tools > :global(.button) {
      display: none;
    }
    .again {
      display: contents;
    }
  }
  :global([data-tv]) .tools {
    display: none;
  }
</style>
