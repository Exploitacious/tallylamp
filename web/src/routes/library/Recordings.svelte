<script lang="ts">
  import { play, playCard } from '../../lib/actions';
  import { data, house as line, marks, session, type Recording, type Series } from '../../lib/api';
  import { laterData } from '../../lib/api/later';
  import { clock } from '../../lib/clock.svelte';
  import { atClock } from '../../lib/format/before';
  import { ago, clockTime, dayName, left, midway, through, when } from '../../lib/format/time';
  import { many, size } from '../../lib/format/words';
  import { shelve, upNext, type Group } from '../../lib/series/shelf';
  import {
    Button,
    contextMenu,
    EmptyState,
    Icon,
    IconButton,
    menu,
    Plate,
    Progress,
    RowCard,
    Skeleton,
  } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { router } from '../../router';
  import { openSeries } from '../../series/open';
  import Coming from './Coming.svelte';
  import Head from './Head.svelte';
  import OneSeries from './OneSeries.svelte';
  import { channelOf, isGone, lengthOf, nameOf, recordingMenu, remove, stopNow } from './recordings';
  import { hourOf } from '../../lib/format/words';

  let { recordings }: { recordings: Recording[] } = $props();

  const rules = laterData.series();
  // Free space is for adults: it comes with the settings of the house.
  const house = $derived(session.kid ? undefined : data.house());
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const here = $derived(recordings.filter((r) => !isGone(r)));
  const of = (...states: string[]) => here.filter((r) => states.includes(r.state));
  const running = $derived(of('recording'));
  const ahead = $derived([...of('waiting'), ...of('scheduled').sort((a, b) => a.start - b.start)]);
  /** Enough for the coming days; the rest is one press away. */
  const FEW = 6;
  let all = $state(false);
  const coming = $derived(all ? ahead : ahead.slice(0, FEW));
  const missed = $derived(of('missed').sort((a, b) => b.start - a.start));
  const series = $derived((rules.data ?? []).filter((s) => !marks.gone(`series/${s.id}`)));
  const ruleOf = (r: Recording): Series | undefined => series.find((s) => s.id === r.series);

  /** What a running one keeps only a part of: the line is told as that changes, a list is as old as its reading. */
  const partOf = (r: Recording) => (line.line.recording?.id === r.id ? line.line.recording.part : r.part);
  const seen = (r: Recording) => marks.seen(r.card);
  const shelves = $derived(shelve(here, series, seen, h24));
  const show = $derived(router.match?.query.get('show'));
  const one = $derived(show ? shelves.groups.find((g) => g.id === show) : undefined);

  const used = $derived(here.reduce((n, r) => n + (r.bytes ?? 0), 0));
  const free = $derived(house?.data?.disk.freeBytes);
  const grown = $derived(!session.kid);
  const items = (r: Recording) => recordingMenu(r, ruleOf(r));
  const openMenu = (r: Recording) => (e: MouseEvent) =>
    menu.open(items(r), { at: e.currentTarget as Element, title: nameOf(r) });

  /** A word that stands alone elsewhere, further along in a list: "7.0 GB, protected". */
  const after = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
  /** Where and when: one that is called after its channel has said where. */
  const at = (r: Recording, time: string) =>
    r.card.title === channelOf(r) ? time : `${channelOf(r)}, ${midway(time)}`;
  const about = (r: Recording): string =>
    [
      // Its name says nothing of when, so the day and the hour stand here whole.
      at(r, hourOf(r.card, now, h24) ?? (daysAgo(r.start) ? dayName(r.start, now) : ago(r.stop, now))),
      lengthOf(r),
      r.bytes ? size(r.bytes) : '',
      after(r.keep ? 'Protected' : (r.goes ?? '')),
    ]
      .filter(Boolean)
      .join(', ');
  const daysAgo = (t: number) => now - t > 12 * 3600;
  const howFar = (g: Group): string => {
    const next = g.series?.next;
    const has = g.episodes.length
      ? g.unseen
        ? `${many(g.unseen, 'episode')} to watch`
        : `${many(g.episodes.length, 'episode')}, all watched`
      : '';
    // A schedule named with its hour says only the day of the next one.
    const then = next
      ? `next ${g.title === g.series!.title ? atClock(when(next.start, now, h24)) : midway(dayName(next.start, now))}`
      : g.series
        ? g.series.coming.length
          ? ''
          : 'nothing scheduled yet'
        : '';
    const words = [has, then].filter(Boolean).join(', ');
    return words.charAt(0).toUpperCase() + words.slice(1);
  };
</script>

{#if one}<OneSeries group={one} {seen} />{:else}
  <Head title="Recordings">
    {#if grown}
      <Button icon="record" onclick={() => openSeries()}>Record a series</Button>
      <Button icon="clock" onclick={() => openSeries({ clock: true })}>Set a weekly schedule</Button>
    {/if}
  </Head>

  {#if house?.error && !house.data}
    <Unread
      title="Couldn't load the free space"
      why={house.error.message}
      busy={house.busy}
      again={() => house.refresh()}
    />
  {/if}
  {#if used > 0 || free}
    <div class="room">
      <p class="t-label num">
        {used ? `${size(used)} of recordings` : 'Recording storage'}{#if free}<span class="ink-2">
            {size(free)} free
          </span>{/if}
      </p>
      {#if free}<Progress value={used / (used + free)} label="Recording storage used" />{/if}
    </div>
  {/if}

  {#if !here.length && !series.length && rules.data}
    <!-- The buttons for a series or a time stand in the head: here is only the way that is not one of them. -->
    <EmptyState
      title="No recordings"
      say={grown
        ? 'For one program, choose Record in the guide. To record at the same time each week, set a weekly schedule.'
        : 'To record a program, choose Record in the guide.'}
      icon="record"
    >
      <Button kind="primary" href={router.href('guide')}>Open the guide</Button>
    </EmptyState>
  {/if}

  <div class="stack">
    {#each running as r (r.id)}
      {const end = $derived(r.until ?? r.stop)}
      {const part = $derived(partOf(r))}
      <section
        class="now"
        data-hue={r.card.hue}
        aria-label="Recording now"
        {@attach contextMenu(
          () => items(r),
          () => nameOf(r),
        )}
      >
        <div class="words">
          <p class="t-label state">
            <!-- The channel's name is read whole: on a second line where the card has not the width for one. -->
            <!-- One that is called after its channel says it once, below. -->
            <span class="lamp"></span><span>
              {r.since ? 'Recording' : 'Waiting to record'}
              {r.card.title === channelOf(r) ? '' : `${r.since ? 'on ' : ''}${channelOf(r)}`}
            </span>
          </p>
          <h2 class="t-title cut-2">{r.card.title}</h2>
          {#if part}<p class="t-label">Part of {part}</p>{/if}
          {#if r.note}<p class="t-label ink-2">{r.note}</p>{/if}
          <!-- The booked hour, whenever it really began, and when it ends. -->
          <div class="rail t-small num">
            <span>{when(r.start, now, h24)}</span>
            <Progress value={through(r.start, end, now)} hue label={left(end - now)} />
            <span>until {clockTime(end, h24)}</span>
          </div>
        </div>
        <div class="do" data-nav="row">
          <Button kind="primary" icon="play" onclick={() => playCard(r.card)}>Watch from beginning</Button>
          <Button icon="tv" onclick={() => play({ key: r.channel })}>Watch live</Button>
          {#if grown}<Button icon="stop" onclick={() => stopNow(r)}>
              {r.since ? 'Stop and keep' : 'Cancel recording'}
            </Button>{/if}
          <IconButton icon="more" label="More for {nameOf(r)}" onclick={openMenu(r)} />
        </div>
      </section>
    {/each}

    {#if ahead.length}
      <section aria-labelledby="r-coming">
        <h2 id="r-coming" class="t-head">Upcoming recordings</h2>
        <Coming list={coming} {ruleOf} />
        {#if ahead.length > coming.length}
          <Button size="s" kind="quiet" onclick={() => (all = true)}>Show all {ahead.length}</Button>
        {/if}
      </section>
    {/if}

    {#if !rules.data && rules.error}
      <Unread
        title="Couldn't load your series recordings"
        why={rules.error.message}
        busy={rules.busy}
        again={() => rules.refresh()}
      />
    {:else if !rules.data}
      <Skeleton w="14rem" />
    {/if}
    {#if shelves.groups.length}
      <section aria-labelledby="r-series">
        <h2 id="r-series" class="t-head">Series</h2>
        <ul class="shows" data-nav="grid">
          {#each shelves.groups as g (g.id)}
            {const next = $derived(upNext(g, seen))}
            <li>
              <a
                class="show"
                href={router.href('library', { tab: 'recordings' }, { show: g.id })}
                data-fk="show/{g.id}"
              >
                {#if g.series}<Plate
                    name={g.series.channelName}
                    logo={g.series.card.logo}
                    plate={g.series.card.plate}
                    hue={g.series.card.hue}
                    width={5}
                  />{:else}<Plate
                    name={g.channel}
                    logo={g.episodes[0]?.card.logo}
                    plate={g.episodes[0]?.card.plate}
                    hue={g.episodes[0]?.card.hue}
                    width={5}
                  />{/if}
                <span class="what">
                  <span class="t-head cut-2">{g.title}</span>
                  <span class="t-small ink-2 cut-2 num">{howFar(g)}</span>
                  {#if g.bytes}<span class="t-small ink-3 num">{size(g.bytes)}</span>{/if}
                </span>
              </a>
              {#if next}<IconButton
                  icon="play"
                  label="Play {g.title}, {dayName(next.start, now)}"
                  onclick={() => playCard(next.card)}
                />{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if shelves.single.length}
      <section aria-labelledby="r-done">
        <h2 id="r-done" class="t-head">Recorded</h2>
        <div class="rows" data-nav="list">
          {#each shelves.single as r (r.id)}
            <div>
              <RowCard card={r.card} sub={about(r)} menu={() => items(r)}>
                {#snippet trailing()}
                  <IconButton icon="more" label="More for {nameOf(r)}" size="s" tabindex={-1} onclick={openMenu(r)} />
                {/snippet}
              </RowCard>
              <!-- Whole and in words, under its row: a finger finds no tooltip, and beside the name it was cut or gone. -->
              {#if r.note}<p class="note t-small ink-2"><Icon name="warn" size={1.125} /><span>{r.note}</span></p>{/if}
            </div>
          {/each}
        </div>
      </section>
    {/if}

    {#if missed.length}
      <section aria-labelledby="r-missed">
        <h2 id="r-missed" class="t-head">Missed</h2>
        <ul class="rows" data-nav="list">
          {#each missed as r (r.id)}
            <li>
              <button type="button" class="line" onclick={openMenu(r)}>
                <span class="what">
                  <span class="t-label cut-2">{r.card.title}</span>
                  <span class="t-small ink-2 cut-2 num">{at(r, when(r.start, now, h24))}</span>
                </span>
                <span class="why t-label ink-2">{r.note ?? "It couldn't be recorded."}</span>
              </button>
              {#if grown}<IconButton
                  icon="close"
                  label="Remove {nameOf(r)} from the list"
                  size="s"
                  tabindex={-1}
                  onclick={() => void remove(r)}
                />{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  </div>
{/if}

<style>
  .room {
    display: grid;
    gap: var(--s8);
    max-width: 26rem;
    margin-bottom: var(--s24);
  }
  .room p {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0 var(--s16);
  }
  /* "306 GB free" goes under the sum as one, not a word at a time beside it. */
  .room span {
    white-space: nowrap;
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s32);
    max-width: 60rem;
  }
  .now {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s16) var(--s24);
    padding: var(--s24);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--wash);
  }
  .now .words {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    flex: 1 1 20rem;
    gap: var(--s8);
    min-width: 0;
  }
  .now .do > :global(.plain) {
    background: var(--glass-0);
  }
  .state {
    display: flex;
    align-items: center;
    gap: var(--s8);
    color: var(--ink-2);
  }
  .lamp {
    flex: none;
    width: 0.625rem;
    height: 0.625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .rail {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.625rem;
    color: var(--ink-2);
  }
  .rail > :global(.progress) {
    flex: 1;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
  }
  h2.t-head {
    margin-bottom: var(--s4);
  }
  .rows {
    margin-inline: calc(-1 * var(--s8));
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s8);
    padding-right: var(--s8);
    border-radius: var(--round);
  }
  .line {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s16);
    min-width: 0;
    min-height: 4rem;
    padding: 0.5rem var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .what {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .shows {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 24rem), 1fr));
    gap: var(--s12);
    margin-top: var(--s8);
  }
  .shows li {
    flex-wrap: wrap;
    padding: var(--s12);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--glass-2);
  }
  .show {
    display: flex;
    align-items: center;
    flex: 1 1 8rem;
    gap: var(--s16);
    min-width: 0;
    min-height: 4.5rem;
    border-radius: var(--round);
  }
  .why {
    flex: 0 1 45%;
  }
  .note {
    display: flex;
    gap: 0.375rem;
    margin: 0 var(--s8) var(--s8) 6.75rem;
  }
  .note > :global(svg) {
    flex: none;
    color: var(--warn);
  }
  @media (hover: hover) {
    .rows li:hover {
      background: var(--glass-2);
    }
    .shows li:hover {
      background: var(--glass-3);
    }
  }
  @media (max-width: 699px) {
    /* No room for two columns: why it was missed goes under what was. */
    .line {
      flex-direction: column;
      align-items: stretch;
      gap: 0.125rem;
    }
    .why {
      flex: none;
    }
    .note {
      margin-left: var(--s8);
    }
    .now {
      padding: var(--s16);
    }
  }
  /* Large text on a phone: the logo would leave the series' name a few letters. */
  @media (max-width: 18rem) {
    .show > :global(.plate) {
      display: none;
    }
    /* What runs: its buttons have the card from side to side, their words without the drawings. */
    .now {
      padding-inline: var(--s8);
    }
    .now .do > :global(.button) {
      padding-inline: var(--s8);
    }
    .now .do > :global(.button svg) {
      display: none;
    }
  }
</style>
