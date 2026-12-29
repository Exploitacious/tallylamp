<script lang="ts">
  import { clock } from '../lib/clock.svelte';
  import { left, through } from '../lib/format/time';
  import { onAt, type Listed } from '../lib/player/lineup.svelte';
  import { Plate, Progress, Skeleton } from '../lib/ui';

  interface Props {
    of: Listed | undefined;
    /** The one that is on. */
    current: boolean;
    tabindex: number;
    onpress: () => void;
    /** Why it did not come, and the way to ask again. */
    failed?: string | undefined;
    again?: () => void;
  }
  let { of, current, tabindex, onpress, failed, again }: Props = $props();
  const now = $derived(clock.minute);
  const shows = $derived(of && onAt(of, now));
</script>

{#if of && shows}
  <button
    type="button"
    class={['row', { on: current }]}
    {tabindex}
    data-item
    data-hue={of.channel.hue}
    aria-current={current ? 'true' : undefined}
    onclick={onpress}
  >
    <span class="num t-small n">{of.channel.number}</span>
    <Plate name={of.channel.name} logo={of.channel.logo} plate={of.channel.plate} hue={of.channel.hue} width={3.5} />
    <span class="words">
      <span class="t-label cut">{of.channel.name}</span>
      <span class="t-small cut now">
        {shows.on?.t ??
          (shows.next ? `Next: ${shows.next.t}` : of.channel.lock === 'shut' ? 'Locked' : 'No program information')}
      </span>
      {#if shows.on}<span class="bar"><Progress value={through(shows.on.s, shows.on.e, now)} hue /></span>{/if}
    </span>
    {#if shows.on}<span class="t-small num left">{left(shows.on.e - now)}</span>{/if}
  </button>
{:else if failed}
  <button type="button" class="row" {tabindex} data-item onclick={again}>
    <span class="words"><span class="t-label cut">{failed}</span><span class="t-small">Try again</span></span>
  </button>
{:else}
  <div class="row blank"><Skeleton kind="tube" w="3.5rem" h="2.1875rem" /><Skeleton w="10rem" /></div>
{/if}

<style>
  .row {
    display: flex;
    align-items: center;
    gap: var(--s12);
    width: 100%;
    height: calc(100% - 0.25rem);
    padding: 0 var(--s12) 0 var(--s4);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .n {
    flex: none;
    width: 2rem;
    text-align: right;
    color: var(--ink-3);
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .now,
  .left {
    color: var(--ink-2);
  }
  .left {
    flex: none;
  }
  .bar {
    margin-top: 0.1875rem;
  }
  /* What is on carries the color of its kind, like in the guide. */
  .on {
    background: var(--wash);
  }
  .row:focus-visible:not(.on) {
    background: var(--glass-2);
  }
  @media (hover: hover) {
    .row:not(.on, .blank):hover {
      background: var(--glass-2);
    }
  }
  .blank {
    padding-left: 3rem;
  }
  /* Large text in a narrow window: the bar says how far what is on has got, and the names have the words' room. */
  @media (max-width: 19rem), (min-width: 700px) and (max-width: 43rem) {
    .left {
      display: none;
    }
  }
  /* And on a narrow phone the number and the logo would leave them none at all. */
  @media (max-width: 19rem) {
    .row {
      padding-left: var(--s8);
    }
    .row > :global(.plate),
    .n {
      display: none;
    }
  }
</style>
