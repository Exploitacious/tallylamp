<script lang="ts">
  import type { Card } from '../lib/api';
  import { session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { clockRange, left } from '../lib/format/time';
  import { episodeCode } from '../lib/format/words';
  import { player } from '../lib/player';
  import { Plate, rem } from '../lib/ui';
  import { stage } from './stage.svelte';
  import Bars from './Bars.svelte';

  /**
   * What is being surfed to, large, at once, with the bars filling beside it. It stays a moment after the picture has come, like
   * the name a television puts on a new channel.
   */
  interface Props {
    raised: boolean;
  }
  let { raised }: Props = $props();
  const STAY = 2600;
  const surfing = $derived(player.tune?.how === 'strip');
  const going = $derived(player.zapping ?? (surfing ? player.card : undefined));
  let shown = $state.raw<Card>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    clearTimeout(timer);
    if (going) shown = going;
    else if (player.tune || player.failure || player.conflict) shown = undefined;
    else timer = setTimeout(() => (shown = undefined), STAY);
    return () => clearTimeout(timer);
  });
  const card = $derived(shown);
  const channel = $derived(card?.kind === 'channel');
  const on = $derived(card?.on);
  const h24 = $derived(session.prefs.clock24);
</script>

<p class="vh" role="status">{going ? `${going.title}${going.on ? `, ${going.on.title}` : ''}` : ''}</p>
{#if card}
  <div
    class={['banner', { raised }]}
    aria-hidden="true"
    {@attach stage.under.covers('banner', (el) => el.offsetHeight + (raised ? 8 : 2) * rem())}
  >
    {#if channel}<Plate name={card.title} logo={card.logo} plate={card.plate} hue={card.hue} width={8.5} />{/if}
    <div class="words">
      <p class="t-display cut">
        {#if card.number}<span class="num n">{card.number}</span>{/if}{card.title}
      </p>
      <p class="t-title cut two">
        {channel
          ? (on?.title ?? 'No program information')
          : [episodeCode(card.key), card.sub].filter(Boolean).join(', ')}
      </p>
      <div class="foot">
        <Bars
          since={surfing ? player.tune?.since : undefined}
          full={!going || /bytes|picture/.test(player.tune?.stage ?? '')}
        />
        {#if on}<span class="t-label num two">
            {clockRange(on.start, on.stop, h24)}, {left(on.stop - clock.minute)}
          </span>{/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .banner {
    position: absolute;
    left: calc(var(--s32) + env(safe-area-inset-left, 0px));
    right: var(--s32);
    bottom: calc(var(--s32) + env(safe-area-inset-bottom, 0px));
    z-index: 2;
    display: flex;
    align-items: center;
    gap: var(--s24);
    color: var(--over-ink);
    transition: transform var(--calm) var(--ease);
    animation: in var(--quick) linear;
  }
  /* A shade that belongs to the words, so they read over any picture. */
  .banner::before {
    content: '';
    position: absolute;
    inset: -5rem calc(-1 * var(--s32)) calc(-1 * var(--s32));
    z-index: -1;
    background: linear-gradient(to top, var(--over), var(--over-soft) 55%, var(--over-clear));
  }
  .raised {
    transform: translateY(-6rem);
  }
  .words {
    min-width: 0;
    display: grid;
    gap: 0.125rem;
  }
  .two {
    color: var(--over-ink-2);
  }
  .n {
    margin-right: 0.5em;
    color: var(--over-ink-2);
  }
  .foot {
    display: flex;
    align-items: center;
    gap: var(--s16);
    margin-top: var(--s8);
  }
  :global([data-tv]) .banner {
    left: 2.6667rem;
    bottom: 1.8334rem;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .banner {
      left: calc(var(--s16) + env(safe-area-inset-left, 0px));
      right: var(--s16);
      bottom: calc(var(--s16) + env(safe-area-inset-bottom, 0px));
      gap: var(--s16);
    }
  }
  @keyframes in {
    from {
      opacity: 0;
    }
  }
</style>
