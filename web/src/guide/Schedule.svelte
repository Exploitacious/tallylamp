<script lang="ts">
  import { tick } from 'svelte';
  import { session } from '../lib/api';
  import type { Program } from '../lib/api/model';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, dayName, left, span, through } from '../lib/format/time';
  import { midnight } from '../lib/guide/axis';
  import { canReplay, flagOf, menuOf, phaseOf, programs, replay, watch, type On } from '../lib/guide/programs.svelte';
  import { cancelOf } from '../lib/guide/covers';
  import { look } from '../lib/look.svelte';
  import RecordMark from '../lib/RecordMark.svelte';
  import { contextMenu, Icon, IconButton, Progress } from '../lib/ui';

  /**
   * One channel, day after day: what can still be watched above now, what comes below. Days are drawn when they come near, so a week
   * of quarter hours costs no more than an evening.
   */
  interface Props {
    on: On;
    list: readonly Program[];
    /** Opens what there is to say about one. */
    onabout: (p: Program) => void;
    /** A program somebody came for: it is brought into sight and marked. */
    at?: number | undefined;
    /** Past programs of a channel that can be played back: shown at once, or behind a button. */
    past?: boolean;
    /** Before something starts playing: where it was started from. */
    onplay?: () => void;
    /** Inside a sheet: it stands at now, and what is over is a pull away. */
    inside?: boolean;
  }
  let { on, list, onabout, at, past = $bindable(true), onplay, inside = false }: Props = $props();

  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const shown = $derived(
    list.filter((p) => p.e > now || (past && canReplay(on, p, now)) || (at !== undefined && p.s === at)),
  );
  const days = $derived.by(() => {
    const out: { day: number; programs: Program[] }[] = [];
    for (const p of shown) {
      const day = midnight(p.s);
      const last = out[out.length - 1];
      if (last?.day === day) last.programs.push(p);
      else out.push({ day, programs: [p] });
    }
    return out;
  });
  let box = $state<HTMLElement>();

  /** Brings a moment to the top: now, a day, or the program somebody came for. */
  export function show(t: number | 'now', behavior: ScrollBehavior = 'instant'): void {
    const want =
      t === 'now'
        ? '[data-now]'
        : box?.querySelector(`[data-s="${t}"]`)
          ? `[data-s="${t}"]`
          : `[data-day="${midnight(t)}"]`;
    const el = box?.querySelector<HTMLElement>(want) ?? box?.querySelector<HTMLElement>('[data-s]');
    el?.scrollIntoView({ block: 'start', behavior: look.lean ? 'instant' : behavior });
  }
  // At first it stands at what is on, or at what somebody came for.
  let stood = false;
  $effect(() => {
    if (stood || !box || !shown.length) return;
    stood = true;
    void tick().then(() => {
      if (at !== undefined || inside) show(at ?? 'now');
    });
  });

  function press(p: Program) {
    const phase = phaseOf(p, now);
    if (phase === 'ahead' || (phase === 'past' && !canReplay(on, p, now))) return onabout(p);
    onplay?.();
    if (phase === 'on') watch(on, p);
    else replay(on, p);
  }
  function record(p: Program) {
    const mine = programs();
    if (mine.records(on.key, p)) void mine.unrecord(on, p, mine.recordingOf(on.key, p));
    else void mine.record(on, p);
  }
  const lineMenu = (p: Program) =>
    menuOf(on, p, now, [{ label: 'Program details', icon: 'info', run: () => onabout(p) }]);
  /** What the button of a program that is set would take away: its name, and its hours where those are not the program's. */
  const cancels = (p: Program) => {
    const made = programs().recordingOf(on.key, p);
    const c = made && cancelOf(made, p, h24);
    return c ? [c.label, c.note].filter(Boolean).join(', ') : 'Cancel recording';
  };
</script>

<div bind:this={box} class={['days', { inside }]} data-nav="list">
  {#each days as d (d.day)}
    <section data-day={d.day} style:--n={d.programs.length}>
      <h3 class="t-label">{dayName(d.day, now)}</h3>
      <ul>
        {#each d.programs as p (p.s)}
          {@render line(p)}
        {/each}
      </ul>
    </section>
  {/each}
</div>

{#snippet line(p: Program)}
  {const phase = $derived(phaseOf(p, now))}
  {const records = $derived(programs().records(on.key, p))}
  {const planned = $derived(programs().recordState(on.key, p))}
  {const told = $derived(programs().reminded(on.key, p.s))}
  <li
    class={['line', phase, { came: p.s === at }]}
    data-s={p.s}
    data-now={phase === 'on' ? '' : undefined}
    data-hue={p.h ?? on.hue}
  >
    <button
      type="button"
      class="hit"
      data-fk="p:{p.s}"
      data-item
      onclick={() => press(p)}
      {@attach contextMenu(
        () => lineMenu(p),
        () => p.t,
      )}
    >
      <span class="time t-label num">{clockTime(p.s, h24)}</span>
      <span class="words">
        <span class="t-label name">
          {#if planned}<RecordMark state={planned} />{/if}
          {#if told}<Icon name="bellOn" size={0.9375} />{/if}
          <span class="cut">{p.t}</span>
        </span>
        {#if p.sub || flagOf(p) || phase === 'on'}
          <span class="t-small ink-2 cut num">
            {[phase === 'on' ? left(p.e - now) : '', flagOf(p), p.sub].filter(Boolean).join(', ')}
          </span>
        {/if}
        {#if phase === 'on'}<span class="bar"><Progress value={through(p.s, p.e, now)} hue /></span>{/if}
      </span>
      {#if phase === 'past'}<span class="go"><Icon name="play" size={1.125} /></span>{/if}
      <span class="long t-small ink-3 num">{span(p.e - p.s)}</span>
    </button>
    {#if phase !== 'past' && session.features?.recording !== false}
      <span class={['tools', { kept: records }]}>
        <IconButton
          icon="record"
          label={records ? cancels(p) : 'Record'}
          pressed={records}
          size="s"
          disabled={records && session.kid}
          onclick={() => record(p)}
        />
        {#if phase === 'ahead' && !look.touch}<IconButton
            icon={told ? 'bellOn' : 'bell'}
            label={told ? 'Cancel reminder' : 'Remind me'}
            pressed={told}
            size="s"
            onclick={() => programs().remind(on, p, !told)}
          />{/if}
      </span>
    {/if}
  </li>
{/snippet}

<style>
  /* Its own width, counted in the text's size: a narrow phone and a large text leave the same little room. */
  .days {
    container-type: inline-size;
  }
  section {
    content-visibility: auto;
    contain-intrinsic-size: auto calc(var(--n) * 3.5rem + 2.75rem);
    scroll-margin-top: var(--stand, 0rem); /* the bar is the page's own padding (base.css) */
    /* Room for the rounded ends of the lines: what reaches out of a section is cut. */
    margin: 0 calc(-1 * var(--s8));
    padding: 0 var(--s8);
  }
  h3 {
    position: sticky;
    top: calc(var(--bar) + var(--stand, 0rem));
    z-index: 1;
    padding: var(--s12) 0 var(--s8);
    background: var(--glass-0);
    color: var(--ink-2);
  }
  .inside section {
    scroll-margin-top: 0;
  }
  .inside h3 {
    top: 0;
    background: var(--glass-1);
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--s4);
    min-height: 3.5rem;
    margin: 0 calc(-1 * var(--s8));
    padding-right: var(--s8);
    border-radius: var(--round);
    scroll-margin-top: calc(var(--stand, 0rem) + 2.75rem);
  }
  .inside .line {
    scroll-margin-top: 2.75rem;
  }
  .hit {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s16);
    min-width: 0;
    min-height: 3.5rem;
    padding: 0.375rem var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
    -webkit-touch-callout: none;
  }
  .time {
    flex: none;
    width: 5em; /* "12:30 AM" at whatever size a time has here */
    white-space: nowrap;
    color: var(--ink-2);
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.0625rem;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    min-width: 0;
  }
  .bar {
    max-width: 14rem;
    margin-top: 0.25rem;
  }
  .long {
    flex: none;
  }
  .on {
    background: var(--wash);
  }
  .came:not(.on) {
    background: var(--glass-2);
  }
  .on .time {
    color: var(--ink-1);
  }
  .go {
    flex: none;
    color: var(--ink-2);
  }
  .tools {
    display: flex;
    flex: none;
  }
  .long {
    margin-left: auto;
  }
  /* On a phone "1 hour 30 minutes" takes two lines, and the program's name keeps its room. */
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .long {
      max-width: 4.5rem;
      text-align: right;
    }
  }
  @media (hover: hover) {
    .line:not(.past) .tools {
      min-width: calc(2 * (var(--control) - 0.5rem)); /* one button or two: the lengths stand in line */
    }
    :global(:root:not([data-tv])) .tools:not(.kept) {
      opacity: 0;
    }
    .line:hover .tools,
    .tools:focus-within {
      opacity: 1 !important;
    }
    .line:not(.on):hover {
      background: var(--glass-2);
    }
  }
  /* On the narrowest, how long it runs gives its room to the name: the next line's time says it too. In rem, as large text counts. */
  @media (max-width: 29.9375rem) {
    :global(:root:not([data-tv])) .long {
      display: none;
    }
    .hit {
      gap: var(--s8);
    }
    .name > .cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      white-space: normal;
    }
    /* No lengths to keep in line, so a row with one button holds no room for a second. */
    .line.line .tools {
      min-width: 0;
    }
  }
  /* Two buttons stand above each other where side by side they would leave the name a few letters. */
  @media (max-width: 22.4375rem) {
    .line.line .tools {
      flex-direction: column;
    }
  }
  /* Where a time and a name do not fit side by side, the name goes under the time and the buttons under both. */
  @container (max-width: 17rem) {
    .line {
      flex-wrap: wrap;
    }
    .hit {
      display: grid;
      flex-basis: 100%;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 0.125rem var(--s8);
    }
    .time {
      grid-area: 1 / 1;
      width: auto;
    }
    .go {
      grid-area: 1 / 2;
    }
    .words {
      grid-area: 2 / 1 / 3 / -1;
    }
    .long {
      display: none;
    }
    .name > .cut {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 3;
      line-clamp: 3;
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .line.line .tools {
      flex-direction: row;
      min-width: 0;
      margin-left: auto;
    }
  }
</style>
