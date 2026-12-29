<script lang="ts">
  import { house } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { Lamp, tip } from '../lib/ui';
  import { lampOf, lineWords } from './words';

  interface Props {
    onpress: () => void;
    /** Only the lamp: the phone's bar has no room for words. */
    small?: boolean;
  }
  let { onpress, small = false }: Props = $props();
  const lamp = $derived(lampOf(house.line, house.prompts));
  const words = $derived(lineWords(house.line, clock.minute));
  const spoken = $derived(
    (house.line.recording && words) ||
      house.line.say ||
      (lamp === 'free' ? 'Nothing is streaming' : words) ||
      'Provider connection',
  );
</script>

<button
  type="button"
  class={['lamp t-label', { small }]}
  aria-label="{spoken}. Open Activity"
  onclick={onpress}
  {@attach tip(() => (words ? spoken : 'Nothing is streaming'), 'h')}
>
  <Lamp state={lamp} size={small ? 0.875 : 0.75} />
  <!-- When a recording ends is always read whole: where the room is short, its name gives way. -->
  {#if words && !small}<span class="cut num">{house.line.recording ? house.line.say : words}</span><span
      class="num end"
    >
      {house.line.recording ? words.slice(house.line.say.length) : ''}
    </span>{/if}
</button>

<style>
  .lamp {
    display: flex;
    align-items: center;
    gap: 0.5625rem;
    min-width: var(--control);
    max-width: 28rem;
    height: var(--control);
    padding: 0 0.8125rem;
    border-radius: var(--round);
    justify-content: center;
    transition: transform var(--quick) var(--ease);
  }
  .lamp:active {
    transform: scale(0.97);
  }
  .end {
    flex: none;
    margin-left: -0.3125rem; /* one sentence with the name */
  }
  .end:empty {
    display: none;
  }
  /* Across the room a name and its end are too long beside each other, and the name was lost: the end stands under it. */
  :global(:root[data-tv]) .lamp:has(> .end:not(:empty)) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    row-gap: 0;
    align-content: center;
    height: auto;
    text-align: left;
  }
  :global(:root[data-tv]) .lamp > .end {
    grid-column: 2;
    margin-left: 0;
  }
  .small {
    padding: 0;
  }
  @media (hover: hover) {
    .lamp:hover {
      background: var(--glass-2);
    }
  }
  /* Large text leaves them a few letters of a name in the bar: the lamp says it, and its name to a screen reader has all of them. */
  @media (max-width: 52rem) {
    :global(:root:not([data-tv])) .lamp {
      padding: 0;
    }
    :global(:root:not([data-tv])) .lamp > :is(.cut, .end) {
      display: none;
    }
  }
</style>
