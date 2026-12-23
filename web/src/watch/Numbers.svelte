<script lang="ts">
  import { onMount } from 'svelte';
  import { play } from '../lib/actions';
  import { keys } from '../lib/focus';
  import { player } from '../lib/player';
  import { Plate } from '../lib/ui';
  import { router } from '../router';
  import { Digits } from './digits.svelte';

  const digits = new Digits((c) => {
    if (router.match?.name === 'watch' && player.on) player.tuneTo(c);
    else play(c.play ?? { key: c.key }, c);
  });
  let box = $state<HTMLElement>();
  onMount(() => {
    const off = keys.bind('global', { digit: (p) => digits.type(String(p.digit)) });
    // While a number is being typed these keys belong to it, whatever they do elsewhere.
    const first = (e: KeyboardEvent) => {
      if (!digits.active) return;
      if (e.key === 'Enter') void digits.take();
      else if (e.key === 'Backspace') digits.erase();
      else if (e.key === 'Escape' || e.key === 'GoBack') digits.clear();
      else return;
      e.preventDefault();
      e.stopImmediatePropagation();
    };
    addEventListener('keydown', first, true);
    return () => {
      off();
      digits.clear();
      removeEventListener('keydown', first, true);
    };
  });
  $effect(() => {
    if (digits.active && box && !box.matches(':popover-open')) box.showPopover?.();
  });
</script>

{#if digits.active}
  <div bind:this={box} class="numbers" popover="manual" data-theme="dark" role="status" data-fixed>
    <p class="typed num">{digits.typed}</p>
    {#if digits.none}<p class="t-label two">No channel has that number.</p>
    {:else}
      <ul>
        {#each digits.matches.slice(0, 4) as c, i (c.key)}
          <li class={{ first: i === 0 }}>
            <Plate name={c.title} logo={c.logo} plate={c.plate} hue={c.hue} width={i === 0 ? 4 : 2.75} />
            <span class="words">
              <span class="t-label cut">{c.title}</span>
              {#if i === 0 && c.on}<span class="t-small two cut">{c.on.title}</span>{/if}
            </span>
            <span class="t-small num two">{c.number}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}

<style>
  .numbers {
    position: fixed;
    inset: calc(var(--s24) + env(safe-area-inset-top, 0px)) var(--s24) auto auto;
    z-index: 90;
    width: 19rem;
    margin: 0;
    padding: var(--s16);
    border: 0;
    border-radius: var(--sheet);
    background: var(--over-solid);
    color: var(--over-ink);
    box-shadow: var(--shadow);
  }
  .typed {
    font-size: 4.5rem; /* tokens-ok: read from the sofa while it is typed */
    line-height: 1;
    font-weight: 640;
    font-stretch: 112%;
    letter-spacing: -0.02em;
    text-align: right;
  }
  .two {
    color: var(--over-ink-2);
  }
  ul {
    display: grid;
    gap: var(--s8);
    margin-top: var(--s12);
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s12);
    opacity: 0.72;
  }
  .first {
    opacity: 1;
    padding-bottom: var(--s8);
    box-shadow: 0 1px var(--line-1);
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  :global([data-tv]) .numbers {
    inset: 1.8334rem 2.6667rem auto auto;
  }
</style>
