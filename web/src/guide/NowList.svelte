<script lang="ts">
  import { onMount } from 'svelte';
  import { marks, session } from '../lib/api';
  import type { Program } from '../lib/api/model';
  import type { GuideChannel } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, dayName, left, through } from '../lib/format/time';
  import { cellAt, daysOn, floorHalf, HALF, HOUR, timeOn } from '../lib/guide/axis';
  import { canReplay, menuOf, phaseOf, programs, replay, watch, whenOf, type On } from '../lib/guide/programs.svelte';
  import type { GuideSource, Row } from '../lib/guide/source.svelte';
  import {
    Button,
    Chips,
    contextMenu,
    EmptyState,
    Field,
    Icon,
    IconButton,
    Plate,
    Progress,
    Skeleton,
    VirtualRows,
    type MenuItems,
  } from '../lib/ui';
  import RecordMark from '../lib/RecordMark.svelte';
  import { router } from '../router';
  import DaySheet from './DaySheet.svelte';
  import NoChannels from './NoChannels.svelte';
  import ScopeChips from './ScopeChips.svelte';

  /** The guide in a hand: a list of what is on and what comes next, and one control that moves the whole list in time. */
  interface Props {
    source: GuideSource;
    scope: string;
    filter: string;
    /** The moment to open at, from the address; 0 when none was asked for. */
    asked?: number;
    onpick: (id: string) => void;
    onplay: (on: On, index: number, start: () => void) => void;
    onabout: (on: On, p: Program) => void;
    channelItems: (on: On, index: number) => MenuItems;
  }
  let { source, scope, filter = $bindable(), asked = 0, onpick, onplay, onabout, channelItems }: Props = $props();

  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);

  // ---- time: 0 is now ----

  let time = $state<number>(router.remember('guide-time', (): number => time) ?? 0);
  $effect(() => {
    if (!asked) return;
    time = asked > now ? floorHalf(asked) : 0;
    router.query({ at: undefined });
  });
  $effect(() => {
    if (time && time <= now && time + HALF <= now) time = 0; // it has become now
  });
  const at = $derived(time || now);
  const short = (t: number) => {
    const c = clockTime(t, h24);
    return h24 ? c : c.replace(':00', '');
  };
  const label = (t: number) => {
    const day = dayName(t, now);
    return day === 'Today' ? short(t) : `${day} ${short(t)}`;
  };
  const times = $derived.by(() => {
    const next = floorHalf(now) + HALF;
    const out = [0, next, next + HALF, next + 2 * HALF, next + 4 * HALF];
    const evening = timeOn(now, 20);
    for (let d = 0; d < 4; d++) {
      const t = daysOn(evening, d);
      if (t > next + 4 * HALF && t < source.extent.to) out.push(t);
    }
    if (time && !out.includes(time)) out.push(time); // got to by swiping
    return [...new Set(out)].sort((a, b) => a - b);
  });

  // ---- rows ----

  let range = $state.raw<[number, number]>([0, 14]);
  $effect(() => {
    const s = source;
    s.watched = true;
    return () => s.rest();
  });
  $effect(() => {
    source.look({ row0: range[0], row1: Math.max(range[1], 12), t0: at, t1: at + 2 * HOUR, dx: 0, dy: 1 });
  });
  const get = (i: number): Row | undefined => {
    void source.change;
    return source.row(i);
  };
  function shows(r: Row, t: number) {
    const cells = source.cells(r);
    const cell = cellAt(cells, t);
    const next = cell && cellAt(cells, cell.e);
    return { p: cell?.p, bare: cell?.bare ?? false, next: next?.p, known: !!cell };
  }

  let day = $state(false);
  let dayOf = $state.raw<{ on: GuideChannel; index: number }>();
  function press(r: Row, i: number, p: Program | undefined) {
    const phase = p && phaseOf(p, clock.now());
    if (!p || phase === 'on') return onplay(r.channel, i, () => watch(r.channel, p));
    if (phase === 'past' && canReplay(r.channel, p, clock.now()))
      return onplay(r.channel, i, () => replay(r.channel, p));
    onabout(r.channel, p);
  }

  const rowMenu = (c: GuideChannel, i: number, p: Program | undefined): MenuItems => [
    ...menuOf(c, p, clock.now()),
    p && { label: 'Program details', icon: 'info', run: () => onabout(c, p) },
    ...channelItems(c, i),
  ];

  // ---- a swipe moves the time ----

  let list = $state<HTMLElement>();
  let pull = $state(0);
  let from: { x: number; y: number; id: number; on: boolean } | undefined;
  let came = $state(0);
  const step = (by: number) => {
    const base = time || floorHalf(now);
    const to = base + by * HALF;
    if (to >= source.extent.to - HALF) return;
    time = to <= floorHalf(now) && by < 0 ? 0 : to;
    came = by;
  };
  function down(e: PointerEvent) {
    if (e.pointerType === 'mouse') return;
    from = { x: e.clientX, y: e.clientY, id: e.pointerId, on: false };
  }
  function move(e: PointerEvent) {
    if (!from || from.id !== e.pointerId) return;
    const dx = e.clientX - from.x;
    if (!from.on) {
      if (Math.abs(e.clientY - from.y) > 12) return void (from = undefined);
      if (Math.abs(dx) < 14) return;
      from.on = true;
      list?.setPointerCapture(e.pointerId);
    }
    // Before now there is nothing on the list to go to.
    pull = dx > 0 && !time ? dx * 0.12 : dx * 0.55;
  }
  let swiped = false;
  function up() {
    if (!from) return;
    swiped = from.on;
    from = undefined;
    const by = pull < -36 ? 1 : pull > 36 ? -1 : 0;
    pull = 0;
    if (by) step(by);
    setTimeout(() => (swiped = false), 60);
  }

  // ---- the filter ----

  let finding = $state(filter !== '');
  let field = $state<HTMLInputElement>();
  function find() {
    finding = !finding;
    if (!finding) filter = '';
    else queueMicrotask(() => field?.focus());
  }
  onMount(() => source.warm());
  const empty = $derived(source.ready && source.total === 0 && source.confirmed);
</script>

<div class="top" data-fixed>
  <ScopeChips value={scope} {onpick} />
  <div class="line">
    <div class="times">
      <Chips
        label="Time"
        chips={times.map((t) => ({ value: String(t), label: t ? label(t) : 'Now' }))}
        value={String(time)}
        onchange={(v) => ((came = Number(v) > time ? 1 : -1), (time = Number(v)))}
      />
    </div>
    <IconButton
      icon={finding ? 'close' : 'filter'}
      label={finding ? 'Stop filtering' : 'Filter channels'}
      onclick={find}
    />
  </div>
  {#if finding}
    <Field
      bind:el={field}
      bind:value={filter}
      label="Filter channels"
      quiet
      icon="filter"
      placeholder="Filter channels"
    />
  {/if}
</div>

{#if empty}
  <NoChannels {scope} q={source.q} star="Long press a channel and choose Add to favorites." {onpick} />
{:else if source.problem && (!source.ready || (!source.confirmed && !source.total))}
  <EmptyState title="Couldn't load the guide" say={source.problem.message} icon="refresh">
    <Button kind="primary" onclick={() => source.retry()}>Try again</Button>
  </EmptyState>
{:else}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    bind:this={list}
    class={['list', { pulled: pull !== 0 }]}
    style:transform={pull ? `translateX(${pull}px)` : null}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
    onclickcapture={(e) => {
      if (!swiped) return;
      e.stopPropagation();
      e.preventDefault();
    }}
  >
    {#key time}
      <div class={['page', { later: came > 0, sooner: came < 0 }]}>
        <VirtualRows
          total={source.ready ? source.total : 14}
          {get}
          onrange={(a, b) => (range = [a, b])}
          height={4.75}
          label="Channels"
          name="guide:{scope}"
        >
          {#snippet row(r, x)}
            {#if r}{@render channel(r, x.index, x.tabindex)}{:else}
              <div class="row">
                <span class="hit">
                  <Skeleton kind="tube" w="4.25rem" h="2.65rem" />
                  <span class="words"><Skeleton w="5rem" /><Skeleton w="{9 + ((x.index * 5) % 6)}rem" /></span>
                </span>
              </div>
            {/if}
          {/snippet}
        </VirtualRows>
      </div>
    {/key}
  </div>
{/if}

{#snippet channel(r: Row, i: number, tabindex: number)}
  {const c = $derived(r.channel)}
  {const s = $derived(shows(r, at))}
  {const p = $derived(s.p)}
  {const on = $derived(!!p && phaseOf(p, now) === 'on')}
  {const planned = $derived(p && programs().recordState(c.key, p))}
  <div class="row" data-hue={p?.h ?? c.hue}>
    <button
      type="button"
      class="hit"
      {tabindex}
      data-item
      data-fk={c.key}
      onclick={() => press(r, i, p)}
      {@attach contextMenu(
        () => rowMenu(c, i, p),
        () => (p ? p.t : c.name),
      )}
    >
      <Plate name={c.name} logo={c.logo} plate={c.plate} hue={c.hue} width={4.25} />
      <span class="words">
        <span class="t-small ink-2 num who">
          <span class="cut">{c.name}</span>
          {#if marks.fav(c) && scope !== 'fav'}<Icon name="starOn" size={0.75} />{/if}
          {#if p}<span class={['left', { on }]}>{on ? left(p.e - now) : whenOf(p, now, h24)}</span>{/if}
        </span>
        <span class="t-label what">
          {#if planned}<RecordMark state={planned} />{/if}
          {#if p && programs().reminded(c.key, p.s)}<Icon name="bellOn" size={0.875} />{/if}
          <span class="cut">
            {p?.t ?? (s.known ? (c.lock === 'shut' ? 'Locked' : 'No program information') : '\u00a0')}
          </span>
        </span>
        {#if on && p}<span class="bar"><Progress value={through(p.s, p.e, now)} hue /></span>{/if}
        {#if s.next}<span class="t-small ink-3 num cut">{short(s.next.s)} {s.next.t}</span>{/if}
      </span>
    </button>
    <IconButton
      icon="calendar"
      label="Schedule for {c.name}"
      kind="quiet"
      tabindex={-1}
      onclick={() => ((dayOf = { on: c, index: i }), (day = true))}
    />
  </div>
{/snippet}

<DaySheet
  bind:open={day}
  on={dayOf?.on}
  onabout={(on, p) => onabout(on, p)}
  onplay={() => dayOf && onplay(dayOf.on, dayOf.index, () => undefined)}
/>

<style>
  .top {
    position: sticky;
    top: calc(var(--bar) + env(safe-area-inset-top, 0px));
    z-index: 5;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.125rem;
    margin: calc(-1 * var(--s16)) calc(-1 * var(--gutter)) var(--s4);
    padding-bottom: var(--s8);
    background: var(--glass-0);
    box-shadow: 0 1px var(--line-1);
  }
  /* A window shorter than its tools and a row, in the text's size: they scroll away with the page. */
  @media (max-height: 20em) {
    .top {
      position: static;
    }
  }
  .top > :global(.field) {
    margin: var(--s4) var(--gutter) 0;
  }
  .line {
    display: flex;
    align-items: center;
    min-width: 0;
    padding-right: var(--s8);
  }
  .times {
    flex: 1;
    min-width: 0;
    padding-left: var(--gutter);
    overflow: hidden;
    /* What goes on under the edge fades there; the space after the last chip is as wide. */
    -webkit-mask-image: linear-gradient(to right, var(--video) calc(100% - 1.25rem), transparent);
    mask-image: linear-gradient(to right, var(--video) calc(100% - 1.25rem), transparent);
  }
  .times :global(.chips) {
    margin-right: 0;
  }
  .list {
    margin: 0 calc(-1 * var(--s8));
    touch-action: pan-y;
  }
  .list:not(.pulled) {
    transition: transform var(--calm) var(--ease);
  }
  .later {
    animation: later var(--calm) var(--ease);
  }
  .sooner {
    animation: sooner var(--calm) var(--ease);
  }
  @keyframes later {
    from {
      opacity: 0;
      transform: translateX(3rem);
    }
  }
  @keyframes sooner {
    from {
      opacity: 0;
      transform: translateX(-3rem);
    }
  }
  .row {
    display: flex;
    align-items: center;
    height: 4.75rem;
  }
  .hit {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s12);
    min-width: 0;
    height: 100%;
    padding: 0 var(--s4) 0 var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
    -webkit-touch-callout: none;
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  .who,
  .what {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    min-width: 0;
  }
  .left {
    margin-left: auto;
    color: var(--ink-3);
    white-space: nowrap;
  }
  /* On the narrowest the channel's name has the line: the bar says how far what is on has got. In rem, so that large text counts. */
  @media (max-width: 22.45rem) {
    .left.on {
      display: none;
    }
  }
  /* At large text the logo and a full button would leave a program a few letters: the channel is named in words anyway. */
  @media (max-width: 17rem) {
    .hit > :global(.plate) {
      display: none;
    }
    .row > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
  .bar {
    margin: 0.0625rem 0 0.125rem;
  }
  .hit:active {
    background: var(--glass-2);
  }
</style>
