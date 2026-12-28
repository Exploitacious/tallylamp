<script lang="ts">
  import { onMount } from 'svelte';
  import { look } from '../look.svelte';
  import Icon from './Icon.svelte';

  /**
   * Four to eight digits, by finger, by keyboard or by remote. It cannot know how long a PIN is, and says nothing about it: a
   * wrong try costs one, so it only asks when OK is pressed.
   */
  interface Props {
    label: string;
    /** Tries it. Returns the sentence to show when it was not right. */
    onpin: (pin: string) => Promise<string | undefined>;
    /** What OK says. */
    ok?: string;
  }
  let { label, onpin, ok = 'OK' }: Props = $props();
  const LEAST = 4;
  const MOST = 8;
  let pin = $state('');
  let wrong = $state<string>();
  let busy = $state(false);

  function add(d: string) {
    if (busy || pin.length >= MOST) return;
    wrong = undefined;
    pin += d;
  }
  const erase = () => {
    pin = pin.slice(0, -1);
  };
  async function go() {
    if (busy || pin.length < LEAST) return;
    busy = true;
    try {
      wrong = await onpin(pin);
    } finally {
      busy = false;
      pin = '';
    }
  }
  // Before anything else that listens for digits: here they are not a channel.
  onMount(() => {
    const down = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      if (/^\d$/.test(e.key)) add(e.key);
      else if (e.key === 'Backspace') erase();
      else if (e.key === 'Enter' && pin.length >= LEAST && !(look.remote && document.activeElement?.closest('.keys')))
        void go();
      else return;
      e.preventDefault();
      e.stopPropagation();
    };
    addEventListener('keydown', down, true);
    return () => removeEventListener('keydown', down, true);
  });
</script>

<div class="pad" role="group" aria-label={label}>
  <p class="t-label label">{label}</p>
  <p class="dots" role="status" aria-label="{pin.length} {pin.length === 1 ? 'digit' : 'digits'} typed">
    {#each { length: Math.max(LEAST, pin.length) } as _, i (i)}
      <span class={{ on: i < pin.length }}></span>
    {/each}
  </p>
  <p class="wrong t-small" role="alert">{wrong ?? ''}</p>
  <div class="keys num" data-nav="grid">
    {#each ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as d (d)}
      <button type="button" class="t-title" data-autofocus={d === '5' ? '' : undefined} onclick={() => add(d)}>
        {d}
      </button>
    {/each}
    <button type="button" class="t-label soft" aria-label="Erase the last digit" disabled={!pin} onclick={erase}>
      <Icon name="back" size={1.5} />
    </button>
    <button type="button" class="t-title" onclick={() => add('0')}>0</button>
    <button
      type="button"
      class={['t-label ok', { ready: pin.length >= LEAST }]}
      aria-disabled={pin.length < LEAST || busy}
      onclick={() => void go()}
    >
      {ok}
    </button>
  </div>
</div>

<style>
  .pad {
    display: grid;
    justify-items: center;
    gap: var(--s8);
    /* With large text its own width is more than a phone's sheet has. */
    width: min(15rem, 100%);
    margin-inline: auto;
  }
  .label {
    text-align: center;
  }
  .dots {
    display: flex;
    gap: var(--s12);
    height: 1.25rem;
    align-items: center;
  }
  .dots span {
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 0.25rem;
    corner-shape: squircle;
    box-shadow: inset 0 0 0 1.5px var(--ink-3);
  }
  .dots .on {
    background: var(--ink-1);
    box-shadow: none;
  }
  .wrong {
    min-height: calc(2 * var(--t-small-l));
    text-align: center;
    text-wrap: balance;
  }
  .keys {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: var(--s8);
    width: 100%;
  }
  button {
    display: grid;
    place-items: center;
    height: 3.25rem;
    border-radius: var(--tube-s);
    corner-shape: squircle;
    background: var(--glass-2);
    text-align: center;
    transition: transform var(--quick) var(--ease);
  }
  button:active {
    transform: scale(0.95);
  }
  .soft {
    background: none;
    color: var(--ink-2);
  }
  .soft:disabled {
    opacity: 0.35;
  }
  .ok {
    background: none;
    color: var(--ink-3);
  }
  .ready {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  @media (hover: hover) {
    button:not(.ready, .soft):hover {
      background: var(--glass-3);
    }
  }
</style>
