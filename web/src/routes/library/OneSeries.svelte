<script lang="ts">
  import { onMount } from 'svelte';
  import { playCard } from '../../lib/actions';
  import { invalidate, notices, session, type Recording, type Series } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { focusFirst } from '../../lib/focus';
  import { clockTime, dayName, left } from '../../lib/format/time';
  import { toldRecording } from '../../lib/record';
  import { many, size } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { ask } from '../../lib/series/ask';
  import { upNext, type Group } from '../../lib/series/shelf';
  import { Button, IconButton, menu, RowCard, type MenuItems } from '../../lib/ui';
  import { router } from '../../router';
  import { openSeries } from '../../series/open';
  import Coming from './Coming.svelte';
  import Head from './Head.svelte';
  import { ended, endSeries, isGone, recordingMenu, removeAll, lengthOf } from './recordings';

  /** One show that was recorded: its episodes, what comes next, what is left out and why, and the rule to change. */
  let { group, seen }: { group: Group; seen: (r: Recording) => boolean } = $props();
  const s = $derived(group.series);
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const grown = $derived(!session.kid);
  const next = $derived(upNext(group, seen));
  const coming = $derived((s?.coming ?? []).filter((r) => !isGone(r) && r.state !== 'recording'));
  const done = $derived(group.episodes.filter(seen));

  const date = (r: Recording) => dayName(r.start, now);
  const named = (r: Recording) => (r.card.sub && r.card.sub !== r.channelName ? r.card.sub : '');
  const about = (r: Recording) =>
    [named(r) ? date(r) : clockTime(r.start, h24), r.code, lengthOf(r), r.bytes ? size(r.bytes) : '']
      .filter(Boolean)
      .join(', ');
  const card = (r: Recording) => ({ ...r.card, title: named(r) || date(r), seen: seen(r) });
  /** Over a menu nothing stands beside the day: the hour goes with it, as two can be of one day. */
  const headed = (r: Recording) => named(r) || `${date(r)} at ${clockTime(r.start, h24)}`;
  /** "Resume Ada Park, 24 minutes left". With one episode its name says nothing. */
  const verb = (r: Recording) => {
    const p = r.card.progress;
    const what = group.episodes.length > 1 ? ` ${named(r) || date(r)}` : '';
    return p && p.pos > 30 && !seen(r)
      ? `Resume${what}, ${left(p.dur - p.pos)}`
      : `${seen(r) ? 'Watch' : 'Play'}${what}${seen(r) ? ' again' : ''}`;
  };
  /** The rule without the name that stands above it. */
  const says = $derived.by(() => {
    if (!s) return `On ${group.channel}. New episodes are not recorded.`;
    const rest = s.say.startsWith(`${s.title}, `) ? s.say.slice(s.title.length + 2) : s.say;
    return rest.charAt(0).toUpperCase() + rest.slice(1);
  });

  // With a remote the way goes on from the button, not from the places on the left.
  let buttons = $state<HTMLElement>();
  onMount(() => {
    if (!look.remote) return;
    const t = setTimeout(() => buttons && focusFirst(buttons), 80);
    return () => clearTimeout(t);
  });

  /** A locked one is unlocked and read before the form is drawn: it would show, and could save, "Locked". */
  function edit(s: Series) {
    if (s.card.lock !== 'shut') return openSeries({ series: s });
    ask.now(s.id).then((series) => openSeries({ series }), notices.fail);
  }

  let asking = $state<number>();
  async function anyway(start: number) {
    if (!s) return;
    asking = start;
    try {
      const rec = await ask.anyway(s.id, start);
      invalidate('recordings', 'series', 'library', 'program');
      toldRecording(rec);
    } catch (err) {
      notices.fail(err);
    }
    asking = undefined;
  }
  const lines = (watched: Recording[], rule: Series | undefined, title: string): MenuItems => [
    watched.length > 0 && {
      label: `Delete ${many(watched.length, 'watched episode')}`,
      icon: 'trash',
      moved: () =>
        watched.every((w) => done.some((r) => r.id === w.id))
          ? undefined
          : `The watched episodes of ${title} were changed meanwhile.`,
      run: () => void removeAll(watched, title),
    },
    rule && {
      label: rule.rule.minutes ? 'Stop recording this time slot' : 'Stop recording this series',
      note: 'Recorded episodes are kept',
      icon: 'stop',
      moved: ended(rule),
      run: () => {
        void endSeries(rule).then((over) => over && router.go(router.href('library', { tab: 'recordings' })));
      },
    },
  ];
  const more = (e: MouseEvent) =>
    menu.open(lines(done, s, group.title), { at: e.currentTarget as Element, title: group.title });
</script>

<p class="back">
  <a class="t-label ink-2" href={router.href('library', { tab: 'recordings' })}>Recordings</a>
</p>
<Head title={group.title} />
<div class="stack" data-nav="list">
  <div class="top">
    <p class="t-body">{says}</p>
    {#if group.bytes}<p class="t-small ink-2 num">
        {many(group.episodes.length, 'episode')}, {group.unseen ? `${group.unseen} unwatched` : 'all watched'}, {size(
          group.bytes,
        )}
      </p>{/if}
    <div class="do" data-nav="row" bind:this={buttons}>
      {#if next}<Button kind="primary" icon="play" onclick={() => playCard(next.card)}>{verb(next)}</Button>{/if}
      {#if grown && s}<Button onclick={() => edit(s)}>Edit rule</Button>{/if}
      {#if grown && (s || done.length)}<IconButton icon="more" label="More for {group.title}" onclick={more} />{/if}
    </div>
  </div>

  {#if s}
    <section aria-labelledby="o-next">
      <h2 id="o-next" class="t-head">Upcoming</h2>
      {#if coming.length}<Coming list={coming} ruleOf={() => s} own />
        {#if s.archive}<p class="t-small ink-2 note">
            If the provider connection is busy then, it is saved from catch-up afterwards.
          </p>{:else if coming.some((r) => !r.must && !r.clash)}<p class="t-small ink-2 note">
            If someone is streaming then, they are asked first. {s.channelName} has no catch-up to save it from later.
          </p>{/if}
      {:else}<p class="t-label ink-2">{s.wait}</p>{/if}
      {#if s.leftOut.length}
        <h3 class="t-label ink-2">Skipped episodes</h3>
        <ul class="out" data-nav="list">
          {#each s.leftOut as x (x.start)}
            <li>
              <span class="time t-label num">
                {dayName(x.start, now)}<span class="t-small ink-2">{clockTime(x.start, h24)}</span>
              </span>
              <span class="what">
                <span class="t-label cut-2">{x.why}</span>
                {#if x.sub || x.code}<span class="t-small ink-2 cut">
                    {[x.sub, x.code].filter(Boolean).join(', ')}
                  </span>{/if}
              </span>
              {#if grown}<Button size="s" busy={asking === x.start} onclick={() => void anyway(x.start)}>
                  Record anyway
                </Button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}

  <section aria-labelledby="o-here">
    <h2 id="o-here" class="t-head">Episodes</h2>
    {#if group.episodes.length}
      <div class="rows" data-nav="list">
        {#each group.episodes as r (r.id)}
          <div class="episode">
            <RowCard card={card(r)} heading={headed(r)} sub={about(r)} menu={() => recordingMenu(r, s)}>
              {#snippet trailing()}
                {#if r.goes || r.keep}<span class="t-small ink-2 fate cut">{r.keep ? 'Protected' : r.goes}</span>{/if}
                {#if seen(r)}<span class="t-small ink-2">Watched</span>{/if}
                <IconButton
                  icon="more"
                  label="More for {headed(r)}"
                  size="s"
                  tabindex={-1}
                  onclick={(e) => menu.open(recordingMenu(r, s), { at: e.currentTarget as Element, title: headed(r) })}
                />
              {/snippet}
            </RowCard>
            {#if r.note}<p class="t-small ink-2 say">{r.note}</p>{/if}
            {#if r.about && !seen(r)}<p class="t-small ink-2 cut-2 say">{r.about}</p>{/if}
          </div>
        {/each}
      </div>
    {:else}<p class="t-label ink-2">No episodes recorded yet.</p>{/if}
  </section>
</div>

<style>
  .back {
    margin-bottom: var(--s4);
  }
  .back a:hover {
    color: var(--ink-1);
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s32);
    max-width: 60rem;
  }
  .top {
    display: grid;
    gap: var(--s8);
    margin-top: calc(-1 * var(--s8));
  }
  .top .t-body {
    max-width: 42rem;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
    margin-top: var(--s8);
  }
  h2 {
    margin-bottom: var(--s4);
  }
  h3 {
    margin-top: var(--s16);
  }
  .note {
    margin-top: var(--s4);
  }
  .rows {
    margin-inline: calc(-1 * var(--s8));
  }
  .out li {
    display: flex;
    align-items: center;
    gap: var(--s16);
    min-height: 3.5rem;
  }
  .time {
    display: grid;
    flex: none;
    width: 9.5rem;
  }
  .what {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  .say {
    margin: 0 var(--s8) var(--s12) 6.75rem;
    max-width: 38rem;
  }
  .fate {
    max-width: 16rem;
  }
  @media (max-width: 699px) {
    .time {
      width: 6.25rem;
    }
    .out li {
      gap: var(--s12);
    }
    .fate {
      display: none;
    }
    /* "Record anyway" goes under the reason where the two do not fit beside each other. */
    .out li {
      flex-wrap: wrap;
      justify-content: flex-end;
    }
    .what {
      flex-basis: 9rem;
    }
    .say {
      margin-left: var(--s8);
    }
  }
</style>
