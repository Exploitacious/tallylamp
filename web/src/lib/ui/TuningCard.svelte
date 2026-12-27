<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import Lamp from './Lamp.svelte';

  /**
   * The one loud moment: a test card with the name of what is being opened. Its parts fill in as the server reports real
   * steps, so it is never a spinner: the grid draws while we open, the bars fill while the provider thinks, the circle closes
   * when the first bytes arrive, and the picture opens like an iris.
   *
   * It fills its box and scales with it, from the whole window down to the mini player.
   */
  interface Props {
    name: string;
    /** What is on there, or the episode. */
    sub?: string | undefined;
    number?: number | undefined;
    /** Set while opening; unset once the picture is there. */
    tune?:
      | {
          since: number;
          stage: 'line' | 'opening' | 'bytes' | 'picture';
          say: string;
          /** Milliseconds the provider usually takes: the bars are full a little after that. */
          usual?: number | undefined;
        }
      | undefined;
    /** Set when it did not work: one sentence. */
    failure?: { say: string } | undefined;
    /** At most two buttons, shown with a failure. */
    actions?: Snippet;
    /** Goes away without its flourish: what it was for is already here, or something else shows the wait. */
    quick?: boolean;
  }
  let { name, sub, number, tune, failure, actions, quick = false }: Props = $props();

  const BARS = ['general', 'kids', 'docs', 'sport', 'film', 'news', 'music'];
  const COLS = Array.from({ length: 15 }, (_, i) => i - 7);
  const ROWS = Array.from({ length: 11 }, (_, i) => i - 5);
  const SOON = 4000; // ms the seven bars take at least; longer where the provider is known to
  const LONG = 6000; // a picture that takes longer than this to come out of its bytes gets a word

  let phase = $state<'hidden' | 'up' | 'iris'>('hidden');
  let waited = $state(0);
  let opened = $state(0); // performance.now() when opening began
  let arrived = $state(0); // and when bytes did
  const stage = $derived(tune?.stage ?? (phase === 'iris' ? 'picture' : 'line'));
  const past = $derived({
    opening: stage !== 'line',
    bytes: stage === 'bytes' || stage === 'picture',
    picture: stage === 'picture',
  });

  $effect(() => {
    if (tune || failure) {
      phase = 'up';
      return;
    }
    if (untrack(() => phase) !== 'up') return;
    if (untrack(() => quick)) {
      phase = 'hidden';
      return;
    }
    phase = 'iris';
    const t = setTimeout(() => (phase = 'hidden'), 520);
    return () => clearTimeout(t);
  });
  $effect(() => {
    const on = !!tune && past.opening;
    untrack(() => (opened = on ? opened || performance.now() : 0));
  });
  $effect(() => {
    const on = !!tune && past.bytes;
    untrack(() => (arrived = on ? arrived || performance.now() : 0));
  });
  $effect(() => {
    if (!tune) return;
    const { since } = tune;
    const tick = () => (waited = performance.now() - since);
    tick();
    const t = setInterval(tick, 140);
    return () => clearInterval(t);
  });

  const filled = $derived.by(() => {
    if (past.bytes) return 7;
    if (!tune || !opened) return 0;
    const step = Math.max(SOON, (tune.usual ?? 0) * 1.5) / 7;
    return Math.min(7, Math.floor((tune.since + waited - opened) / step));
  });
  const words = $derived.by(() => {
    if (failure) return failure.say;
    // How long the provider may take is the server's to say: it knows what is usual here.
    if (past.bytes && tune && arrived && tune.since + waited - arrived > LONG)
      return past.picture ? 'This screen is slow to fetch the picture' : 'The picture is taking longer than usual';
    if (tune?.say) return tune.say;
    return { line: '', opening: 'Waiting for the provider', bytes: 'First bytes', picture: '' }[stage];
  });
  /** As large as fits the circle: the longest word on one line, and no more than three lines. */
  const size = $derived.by(() => {
    const words = name.split(/\s+/);
    for (let s = 3.2; s > 1.4; s -= 0.1) {
      const room = 21 / (s * 0.7); // letters to a line
      let lines = 1;
      let used = 0;
      for (const w of words) {
        if (used && used + w.length + 1 > room) {
          lines++;
          used = 0;
        }
        used += w.length + 1;
      }
      if (words.every((w) => w.length <= room) && lines <= 3 && lines * s * 1.02 <= 6.7) return s;
    }
    return 1.4;
  });
</script>

{#if phase !== 'hidden'}
  <div
    class={['tuning', phase, { failed: failure }]}
    data-theme="dark"
    role="status"
    aria-label="{name}{words ? `, ${words}` : ''}"
  >
    <div class="iris"></div>
    <div class={['field', { drawn: past.opening }]}>
      <div class="lines" aria-hidden="true">
        {#each COLS as c (c)}<i class="v" style:--c={c} style:--d={Math.abs(c)}></i>{/each}
        {#each ROWS as r (r)}<i class="h" style:--c={r} style:--d={Math.abs(r)}></i>{/each}
      </div>
      <i class="corner tl"></i><i class="corner tr"></i><i class="corner bl"></i><i class="corner br"></i>
      {#if tune}<i class="sweep"></i>{/if}

      <div class="disc">
        <div class="lamp">
          <Lamp state={past.bytes && !failure ? 'on' : past.opening && !failure ? 'asking' : 'free'} size={1} />
        </div>
        <div class="who">
          <p class="name" style:font-size="max({size}em, var(--t-small))">{name}</p>
          {#if sub}<p class="sub">{sub}</p>{/if}
        </div>
        {#if !failure}
          <div class="bars" aria-hidden="true">
            {#each BARS as hue, i (hue)}<i class={{ full: i < filled }} data-hue={hue}><b></b></i>{/each}
          </div>
          <p class="words">
            <span>
              {words}{#if number && !words}<span class="num">{number}</span>{/if}
            </span>
          </p>
        {/if}
      </div>

      {#if failure}
        <!-- One box, and not inside the disc: the buttons stand under the sentence however many lines it takes, and the
             circle does not cut them. -->
        <div class="trouble">
          <p class="words bad"><span>{words}</span></p>
          <div class="actions">{@render actions?.()}</div>
        </div>
      {/if}

      <div class={['ring', { closed: past.bytes }]} aria-hidden="true">
        <span class="half left"><i></i></span><span class="half right"><i></i></span>
      </div>
    </div>
  </div>
{/if}

<style>
  .tuning {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    overflow: hidden;
    color: var(--over-ink);
    container-type: size;
  }
  /* A hole in the black. It is the picture that grows through it. */
  .iris {
    position: absolute;
    left: 50%;
    top: 50%;
    width: 60vmax;
    height: 60vmax;
    margin: -30vmax 0 0 -30vmax;
    border-radius: 50%;
    box-shadow: 0 0 0 120vmax var(--video);
    transform: scale(0);
  }
  .up {
    background: var(--video);
  }
  .tuning.iris > .iris {
    transform: scale(2.6);
    transition: transform 460ms cubic-bezier(0.5, 0, 0.2, 1);
  }

  .field {
    position: relative;
    flex: none;
    width: 40em;
    height: 30em;
    font-size: calc(min(96vw, 118vh, 60rem) / 40); /* tokens-ok: the card is one drawing, scaled whole */
    font-size: calc(min(96cqw, 118cqh, 60rem) / 40); /* tokens-ok */
    border-radius: 1.6em;
    corner-shape: squircle;
    overflow: hidden;
  }
  /* The name is there with the press. The drawing around it waits a moment: what is in the house already is there sooner. */
  .field::before,
  .disc::before {
    content: '';
    position: absolute;
    inset: 0;
    z-index: -1;
    background: var(--card-field);
  }
  .field {
    isolation: isolate;
  }
  .disc::before {
    background: var(--card-disc);
  }
  .field::before,
  .disc::before,
  .lines,
  .corner,
  .sweep,
  .lamp,
  .bars,
  .words,
  .ring {
    animation: show 160ms 120ms linear backwards;
  }
  @keyframes show {
    from {
      opacity: 0;
    }
  }
  .iris .field {
    opacity: 0;
    transition: opacity 140ms linear;
  }

  .lines i {
    position: absolute;
    background: var(--card-wire);
    transition: transform 420ms var(--ease);
    transition-delay: calc(var(--d) * 26ms);
  }
  .v {
    left: calc(50% + var(--c) * 2.5em);
    top: 0;
    width: 1px;
    height: 100%;
    transform: scaleY(0);
  }
  .h {
    top: calc(50% + var(--c) * 2.5em);
    left: 0;
    height: 1px;
    width: 100%;
    transform: scaleX(0);
  }
  .drawn .lines i {
    transform: none;
  }

  .corner {
    position: absolute;
    width: 2.5em;
    height: 2.5em;
    border: 0.28em solid var(--over-ink);
  }
  .tl {
    top: 1.25em;
    left: 1.25em;
    border-width: 0.28em 0 0 0.28em;
  }
  .tr {
    top: 1.25em;
    right: 1.25em;
    border-width: 0.28em 0.28em 0 0;
  }
  .bl {
    bottom: 1.25em;
    left: 1.25em;
    border-width: 0 0 0.28em 0.28em;
  }
  .br {
    bottom: 1.25em;
    right: 1.25em;
    border-width: 0 0.28em 0.28em 0;
  }

  .sweep {
    position: absolute;
    inset: 0 0 auto;
    height: 5em;
    margin-top: -5em;
    background: linear-gradient(to bottom, transparent, var(--card-wire));
    border-bottom: 1px solid var(--over-track);
    animation:
      show 160ms 120ms linear backwards,
      sweep 3.4s linear infinite;
  }
  @keyframes sweep {
    to {
      transform: translateY(36em);
    }
  }

  .disc,
  .ring {
    position: absolute;
    left: 7.5em;
    top: 2.5em;
    width: 25em;
    height: 25em;
    border-radius: 50%;
  }
  .ring {
    pointer-events: none; /* drawn over the buttons of a failure, never in their way */
  }
  .disc {
    isolation: isolate;
    overflow: hidden;
    text-align: center;
  }
  .lamp {
    position: absolute;
    inset: 2.1em 0 auto;
    display: grid;
    place-items: center;
    font-size: inherit;
  }
  .lamp > :global(svg) {
    width: 1.5em !important;
    height: 1.5em !important;
  }
  .who {
    position: absolute;
    inset: 4.6em 1.6em auto;
    height: 9.4em;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 0.4em;
  }
  .name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
    padding-bottom: 0.08em;
    line-height: 1.02;
    font-weight: 680;
    font-stretch: 122%;
    letter-spacing: -0.02em;
    text-wrap: balance;
  }
  .sub {
    max-width: 15em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    /* The card shrinks with its picture; its words do not go below the smallest role. */
    font-size: max(1.3em, var(--t-small)); /* tokens-ok */
    line-height: 1.25;
    font-weight: 460;
    color: var(--over-ink-2);
  }

  .bars {
    position: absolute;
    inset: 14.4em 0 auto;
    height: 5em;
    display: flex;
  }
  .bars i {
    position: relative;
    flex: 1;
    overflow: hidden;
    background: var(--wash);
  }
  .bars b {
    position: absolute;
    inset: 0;
    background: var(--mark);
    transform: translateY(101%);
    transition: transform 260ms var(--ease);
  }
  .bars .full b {
    transform: none;
  }
  .words {
    position: absolute;
    inset: 20em 5em auto;
    font-size: 1em; /* tokens-ok */
    line-height: 1.3;
    font-weight: 520;
    color: var(--over-ink-2);
  }
  /* The card shrinks with its picture; its words do not go below the smallest role. Where they stand stays in card units. */
  .words > span {
    display: block;
    font-size: max(1em, var(--t-small)); /* tokens-ok */
  }
  .trouble {
    position: absolute;
    z-index: 1;
    inset: 16.7em 9.5em auto;
    display: grid;
    gap: 0.5rem;
    text-align: center;
  }
  .bad {
    position: static;
    font-size: 1.05em; /* tokens-ok */
    color: var(--over-ink);
  }
  .actions {
    pointer-events: auto;
    display: flex;
    justify-content: center;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  /*
   * Two half circles, each turning inside its own half: turned back they leave a gap at the top, turned home they meet. Only
   * transforms move.
   */
  .half {
    position: absolute;
    top: -0.3em;
    bottom: -0.3em;
    width: 12.8em;
    overflow: hidden;
  }
  .left {
    left: -0.3em;
  }
  .right {
    right: -0.3em;
  }
  .half i {
    position: absolute;
    top: 0;
    width: 25.6em;
    height: 25.6em;
    border-radius: 50%;
    border: 0.3em solid var(--over-ink);
    transition: transform 380ms var(--ease);
  }
  .left i {
    left: 0;
    clip-path: polygon(0 0, 50% 0, 50% 100%, 0 100%);
    transform: rotate(-24deg);
  }
  .right i {
    right: 0;
    clip-path: polygon(50% 0, 100% 0, 100% 100%, 50% 100%);
    transform: rotate(24deg);
  }
  .closed .half i {
    transform: none;
  }

  /* Too small to read: the drawing alone still says what is happening. */
  @container (max-width: 15rem) {
    .words,
    .sub,
    .who,
    .actions {
      display: none;
    }
    .bars {
      inset: 9em 0 auto;
      height: 7em;
    }
  }
  /* The mini player: the name, and what went wrong if something did. */
  @container (min-width: 15rem) and (max-width: 23.5rem) {
    .sub {
      display: none;
    }
  }
  /* On a phone the card is small and the words are not: the name and the bars move up to make them room. */
  @container (min-width: 15rem) and (max-width: 36rem) {
    .who {
      height: 7.5em;
    }
    /* Across the room the smallest role is twice as large: a small card has room for the name and what it waits for. */
    :global([data-tv]) .who {
      height: 8em;
      gap: 0;
    }
    :global([data-tv]) .sub {
      display: none;
    }
    :global([data-tv]) .name {
      -webkit-line-clamp: 2;
      line-clamp: 2;
    }
    .failed .who {
      height: 6em;
    }
    .failed .sub {
      display: none;
    }
    .failed .name {
      font-size: max(2.1em, var(--t-small)) !important; /* tokens-ok: part of the drawing */
      -webkit-line-clamp: 2;
      line-clamp: 2;
    }
    .bars {
      inset: 12.6em 0 auto;
      height: 4em;
    }
    .words {
      font-size: 1.3em; /* tokens-ok */
      inset: 13.3em 2.4em auto;
    }
    .trouble {
      inset: 13em 8em auto;
    }
    .bad {
      font-size: 1.35em; /* tokens-ok */
    }
    .sub {
      font-size: max(1.5em, var(--t-small)); /* tokens-ok */
      max-width: 13em;
    }
  }

  :global([data-lean]) .sweep {
    display: none;
  }
  :global([data-lean]) .tuning.iris > .iris {
    display: none;
  }
  @media (prefers-reduced-motion: reduce) {
    .sweep,
    .tuning.iris > .iris {
      display: none;
    }
  }
</style>
