<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { invalidate, notices, session } from '../lib/api';
  import { later } from '../lib/api/later';
  import { clockTime, place, span as length } from '../lib/format/time';
  import { player } from '../lib/player';
  import { Hold, momentAt, partOf, programPieces, type Span } from '../lib/player/scrub';
  import { toldRecording } from '../lib/record';
  import { Button, Chips, Field, IconButton } from '../lib/ui';
  import { router } from '../router';
  import { stage } from './stage.svelte';

  /*
   * Keeping a part of what was on. Two edges on the reel; the picture shows the moment of the one that is being moved, so nobody has to
   * guess. Closing goes back to where the person was.
   */
  const live = untrack(() => player.live);
  const was = untrack(() => ({ at: player.position, edge: player.atEdge, going: player.status === 'playing' }));
  const SHORT = 5;
  const lo = live ? live.windowStart + 1 : 0;
  const hi = live ? Math.floor(live.edge) - 1 : 0;
  const program = untrack(() => player.program);
  const clip = (t: number) => Math.min(hi, Math.max(lo, t));

  let a = $state(clip(program?.s ?? was.at - 300));
  let b = $state(clip(program?.e ?? was.at));
  if (untrack(() => b - a) < 60) a = clip(untrack(() => b) - 300);
  let name = $state(program?.t ?? player.card?.title ?? '');
  let busy = $state(false);
  let moving = $state<'a' | 'b'>();
  let bar = $state<HTMLElement>();
  const hold = new Hold();
  const h24 = $derived(session.prefs.clock24);
  const clockAt = (t: number) => clockTime(t, h24) + `:${String(new Date(t * 1000).getSeconds()).padStart(2, '0')}`;
  const exact = (t: number) => clockAt(t).replace(/ ([AP]M):(\d\d)$/, ':$2 $1');

  /** What the bar covers: the choice with some room around it. It holds still while an edge is moved. */
  const around = (): Span => {
    const room = Math.max(120, (b - a) * 0.6);
    return { from: Math.max(lo, a - room), to: Math.min(hi, b + room) };
  };
  let view = $state.raw<Span>(untrack(around));
  const pieces = $derived(programPieces(view, live?.programs ?? []));

  const PICKS = [
    program && { value: 'program', label: program.t, from: program.s, to: program.e },
    { value: '5', label: 'Last 5 minutes', from: was.at - 300, to: was.at },
    { value: '30', label: 'Last 30 minutes', from: was.at - 1800, to: was.at },
    { value: 'all', label: 'Full buffer', from: lo, to: hi },
  ].filter((p) => !!p);
  const pick = $derived(PICKS.find((p) => Math.abs(clip(p.from) - a) < 1 && Math.abs(clip(p.to) - b) < 1)?.value);
  function choose(v: string) {
    const p = PICKS.find((x) => x.value === v);
    if (!p) return;
    a = clip(p.from);
    b = clip(p.to);
    view = around();
    show(a);
  }

  let last = 0;
  let late: ReturnType<typeof setTimeout> | undefined;
  /** The picture of that moment, not asked for more often than it can come. */
  function show(t: number) {
    clearTimeout(late);
    const go = () => {
      last = performance.now();
      player.seek(t);
    };
    if (performance.now() - last > 160) go();
    else late = setTimeout(go, 170);
  }
  function set(which: 'a' | 'b', t: number) {
    if (which === 'a') a = Math.min(b - SHORT, Math.max(lo, t));
    else b = Math.max(a + SHORT, Math.min(hi, t));
    show(which === 'a' ? a : b);
  }
  const x = (e: PointerEvent) => {
    const r = bar!.getBoundingClientRect();
    return (e.clientX - r.left) / r.width;
  };
  function down(e: PointerEvent) {
    const t = momentAt(view, x(e));
    moving = Math.abs(t - a) < Math.abs(t - b) ? 'a' : 'b';
    bar?.setPointerCapture(e.pointerId);
    set(moving, t);
  }
  function key(which: 'a' | 'b', e: KeyboardEvent) {
    const way = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!way) return;
    e.preventDefault();
    const by = hold.step(way, e.repeat, performance.now());
    if (by) set(which, (which === 'a' ? a : b) + by);
    if (!e.repeat) view = around();
  }

  const close = () => stage.panel === 'keep' && (stage.panel = '');
  onMount(() => {
    player.pause();
    show(b);
    const drop = router.pushLayer(close);
    return () => {
      clearTimeout(late);
      drop();
      if (was.edge) player.toLive();
      else player.seek(was.at);
      if (was.going) player.resume();
      else player.pause();
    };
  });
  async function save() {
    const channel = player.session?.key;
    if (!channel) return;
    busy = true;
    try {
      const rec = await later.record({
        channel,
        start: Math.floor(a),
        stop: Math.ceil(b),
        title: name.trim() || (program?.t ?? player.card?.title ?? ''),
        padStart: 0,
        padStop: 0,
        fromReel: true,
        ...(channel.startsWith('e:') ? { event: channel } : {}),
      });
      invalidate('recordings', 'library', 'home');
      // All of it is here, or the server says what of it is not.
      if (rec.state === 'done')
        notices.say(`Saved ${length(b - a)} of ${name || 'this'} to your recordings.`, { kind: 'good' });
      else toldRecording(rec);
      close();
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet edge(which: 'a' | 'b', t: number, label: string)}
  <span
    class={['edge', which, { moving: moving === which }]}
    style:left="{partOf(view, t) * 100}%"
    role="slider"
    tabindex="0"
    aria-label={label}
    aria-valuemin={Math.floor(lo)}
    aria-valuemax={Math.floor(hi)}
    aria-valuenow={Math.floor(t)}
    aria-valuetext={exact(t)}
    data-autofocus={which === 'a' ? '' : undefined}
    onkeydown={(e) => key(which, e)}
  ></span>
{/snippet}

<section class="keep" aria-label="Save a clip" data-layer data-over-picture>
  <div class="row">
    <h2 class="t-head">Save clip, {place(b - a)}</h2>
    <span class="chips">
      <Chips
        label="Clip length"
        chips={PICKS.map((p) => ({ value: p.value, label: p.label }))}
        value={pick}
        onchange={choose}
      />
    </span>
    <IconButton icon="close" label="Close without saving" kind="bare" onclick={close} />
  </div>

  <div
    bind:this={bar}
    class="bar"
    role="presentation"
    onpointerdown={down}
    onpointermove={(e) => moving && set(moving, momentAt(view, x(e)))}
    onpointerup={() => ((moving = undefined), (view = around()))}
    onpointercancel={() => (moving = undefined)}
  >
    {#each pieces as p (p.from)}
      <i
        class="piece"
        style:left="{partOf(view, p.from) * 100}%"
        style:width="calc({(partOf(view, p.to) - partOf(view, p.from)) * 100}% - 3px)"
      >
        <span class="t-small cut">{p.title}</span>
      </i>
    {/each}
    <i class="chosen" style:left="{partOf(view, a) * 100}%" style:width="{(partOf(view, b) - partOf(view, a)) * 100}%"
    ></i>
    {@render edge('a', a, 'Clip start')}
    {@render edge('b', b, 'Clip end')}
  </div>

  <div class="row foot">
    <div class="from" data-nav="row">
      <span class="t-label num">{exact(a)}</span>
      <Button kind="over" size="s" aria-label="Start 5 seconds earlier" onclick={() => set('a', a - 5)}>
        − 5 seconds
      </Button>
      <Button kind="over" size="s" aria-label="Start 5 seconds later" onclick={() => set('a', a + 5)}>
        + 5 seconds
      </Button>
    </div>
    <div class="name"><Field bind:value={name} label="Clip title" quiet placeholder="Clip title" /></div>
    <div class="from" data-nav="row">
      <Button kind="over" size="s" aria-label="End 5 seconds earlier" onclick={() => set('b', b - 5)}>
        − 5 seconds
      </Button>
      <Button kind="over" size="s" aria-label="End 5 seconds later" onclick={() => set('b', b + 5)}>+ 5 seconds</Button>
      <span class="t-label num">{exact(b)}</span>
    </div>
    <Button kind="primary" icon="reel" {busy} onclick={() => void save()}>Save clip</Button>
  </div>
</section>

<style>
  .keep {
    position: absolute;
    inset: auto 0 0;
    z-index: 4;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s12);
    /* With large text it is taller than a small window: it scrolls, and nothing of it is above the top. */
    max-height: 100%;
    /* The room around an end of the clip that a finger can take hold of is no reason to go sideways. */
    overflow: hidden auto;
    overscroll-behavior: contain;
    padding: var(--s16) calc(var(--s24) + env(safe-area-inset-right, 0px))
      calc(var(--s24) + env(safe-area-inset-bottom, 0px)) calc(var(--s24) + env(safe-area-inset-left, 0px));
    background: var(--over-solid);
    color: var(--over-ink);
    pointer-events: auto;
    animation: rise var(--calm) var(--ease);
    --gutter: 0px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--s16);
    min-width: 0;
  }
  h2 {
    flex: none;
    min-width: 7.5rem;
    font-variant-numeric: tabular-nums;
  }
  .chips {
    flex: 1;
    min-width: 0;
  }
  .bar {
    position: relative;
    height: 3.25rem;
    touch-action: none;
    cursor: ew-resize;
    user-select: none;
    -webkit-user-select: none;
  }
  .piece {
    position: absolute;
    inset-block: 0.375rem;
    display: flex;
    align-items: center;
    border-radius: var(--cell);
    background: var(--glass-2);
    color: var(--ink-2);
    overflow: hidden;
    font-style: normal;
  }
  /* The room beside the name is the name's: a program that has just begun is no wider than its seconds. */
  .piece > span {
    padding: 0 var(--s12);
  }
  .chosen {
    position: absolute;
    inset-block: 0.375rem;
    background: var(--over-near);
    box-shadow:
      inset 0 2px var(--over-ink),
      inset 0 -2px var(--over-ink);
  }
  .edge {
    position: absolute;
    inset-block: 0;
    width: 0.625rem;
    background: var(--over-ink);
    outline-offset: 2px;
  }
  .edge::after {
    content: '';
    position: absolute;
    inset: 30% 0.25rem;
    background: var(--over-solid);
  }
  .edge::before {
    content: '';
    position: absolute;
    inset: 0 -0.875rem;
  }
  .a {
    margin-left: -0.625rem;
    border-radius: 6px 0 0 6px;
  }
  .b {
    border-radius: 0 6px 6px 0;
  }
  .foot {
    justify-content: space-between;
  }
  .from {
    display: flex;
    align-items: center;
    gap: var(--s4);
  }
  .from .num {
    min-width: 6.25rem;
  }
  .from .num:last-child {
    text-align: right;
  }
  .name {
    flex: 1;
    max-width: 22rem;
  }
  /* A desktop's window with large text: the two edges and the button share a row, and the title has the next. */
  @media (min-width: 1000px) and (max-width: 62rem) {
    .foot {
      flex-wrap: wrap;
    }
    .name {
      order: 1;
      flex-basis: 100%;
      max-width: none;
    }
  }
  :global([data-tv]) .keep {
    padding: var(--s16) 2.6667rem 1.8334rem;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .keep {
      padding-inline: calc(var(--s16) + env(safe-area-inset-left, 0px))
        calc(var(--s16) + env(safe-area-inset-right, 0px));
    }
    :global(:root:not([data-tv])) .foot {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--s12);
    }
    /* A finger's room around an end reaches to the edge of the window and not past it. */
    :global(:root:not([data-tv])) .edge::before {
      inset-inline: calc(0.625rem - var(--s16));
    }
    :global(:root:not([data-tv])) .a::before {
      right: -0.875rem;
    }
    :global(:root:not([data-tv])) .b::before {
      left: -0.875rem;
    }
    /* The two edges side by side, each with its time over its buttons. */
    :global(:root:not([data-tv])) .from {
      display: grid;
      grid-template-columns: auto auto;
      justify-content: start;
      order: -1;
    }
    :global(:root:not([data-tv])) .from .num {
      grid-column: 1 / -1;
      order: -1;
    }
    :global(:root:not([data-tv])) .name + .from {
      justify-content: end;
    }
    :global(:root:not([data-tv])) .name {
      max-width: none;
    }
    .keep h2 {
      min-width: 0;
    }
  }
  @media (max-width: 600px) {
    .keep .row:first-child {
      display: grid;
      grid-template-columns: 1fr auto;
    }
    .keep .chips {
      grid-column: 1 / -1;
      order: 3;
    }
  }
  /* On the narrowest, the two edges side by side are wider than the window: one stands under the other. */
  @media (max-width: 22.4375rem) {
    :global(:root:not([data-tv])) .foot {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  /* A tablet with large text: two ends side by side are wider than the window there too. (Never at the usual size.) */
  @media (min-width: 481px) and (max-width: 30rem) {
    :global(:root:not([data-tv])) .foot {
      grid-template-columns: minmax(0, 1fr);
    }
    :global(:root:not([data-tv])) .from,
    :global(:root:not([data-tv])) .name + .from {
      justify-content: start;
    }
  }
  /* And with large text there, each of an edge's buttons has a line of its own. */
  @media (max-width: 19rem) {
    :global(:root:not([data-tv])) .from {
      grid-template-columns: minmax(0, 1fr);
      justify-content: stretch;
    }
  }
  @keyframes rise {
    from {
      transform: translateY(100%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .keep {
      animation: none;
    }
  }
</style>
