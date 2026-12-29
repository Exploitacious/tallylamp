<script lang="ts">
  import { session } from '../lib/api';
  import { titleHref } from '../lib/actions';
  import { clockRange, left } from '../lib/format/time';
  import { episodeCode, subOf } from '../lib/format/words';
  import { clock } from '../lib/clock.svelte';
  import { player } from '../lib/player';
  import { Plate, Poster } from '../lib/ui';
  import { router } from '../router';

  /** What is on: known from the press on, and true for the place being watched, not for now. */
  interface Props {
    /** Under the picture of an upright phone, where there is room. */
    roomy?: boolean;
  }
  let { roomy = false }: Props = $props();
  const card = $derived(player.card);
  const channel = $derived(card?.kind === 'channel' || card?.kind === 'event');
  const p = $derived(player.program);
  /** Of what is named here, and not of what was on before while this one is on its way or asked about. */
  const own = $derived(player.elsewhere ? undefined : player.session);
  const on = $derived(p ? { title: p.t, start: p.s, stop: p.e } : own?.key === card?.key ? undefined : card?.on);
  const h24 = $derived(session.prefs.clock24);
  const second = $derived.by(() => {
    if (!card) return '';
    if (card.kind === 'channel') return on?.title ?? 'No program information';
    // A game is a slot of the provider's: what the guide says of it is mostly nothing, and that is said.
    if (card.kind === 'event') return [card.sub, on ? '' : 'No program information'].filter(Boolean).join(', ');
    if (card.kind === 'episode') return [episodeCode(card.key), card.sub].filter(Boolean).join(', ');
    const spec = own?.here ? '' : own?.line?.split(', ').slice(0, 2).join(', ');
    return card.kind === 'film' && card.year
      ? [card.year, spec].filter(Boolean).join(', ')
      : (subOf(card, clock.minute, h24) ?? '');
  });
  const third = $derived.by(() => {
    if (!on || card?.kind !== 'channel') return '';
    const range = clockRange(on.start, on.stop, h24);
    const spec = own?.here ? undefined : own?.line;
    return [
      range,
      player.atEdge && player.live ? left(on.stop - player.live.edge) : '',
      spec && /HDR|5\.1/.test(spec) ? spec : '', // worth a word when this screen gets it as it is
    ]
      .filter(Boolean)
      .join(', ');
  });
  const href = $derived(
    !card
      ? undefined
      : card.kind === 'channel'
        ? router.href('channel', { key: card.key })
        : card.kind === 'film' || card.kind === 'show'
          ? titleHref(card.key)
          : card.kind === 'episode'
            ? titleHref(card.key.split('/')[0]!)
            : undefined,
  );
</script>

{#if card}
  <svelte:element
    this={href ? 'a' : 'div'}
    class={['titles', { roomy }]}
    {href}
    aria-label={href ? `${card.title}, view details` : undefined}
  >
    <span class={['art', { tall: !channel && card.kind !== 'recording' }]}>
      {#if channel || card.kind === 'recording'}<Plate
          name={card.title}
          logo={card.logo}
          plate={card.plate}
          hue={card.hue}
          width={roomy ? 5 : 4.25}
        />{:else}<Poster card={{ ...card, progress: undefined, inHouse: false }} width={44} eager />{/if}
    </span>
    <span class="words">
      <span class={['cut', roomy ? 't-title' : 't-head']}>{card.title}</span>
      {#if second}<span class="t-label two cut num">
          {second}{#if third && !roomy}<span class="when">{third}</span>{/if}
        </span>{/if}
      {#if third && roomy}<span class="t-small two num">{third}</span>{/if}
    </span>
  </svelte:element>
{/if}

<style>
  .titles {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-width: 0;
    border-radius: var(--round);
    color: var(--over-ink);
  }
  .art {
    flex: none;
  }
  .tall {
    width: 2rem;
  }
  .roomy .tall {
    width: 3.25rem;
  }
  .words {
    display: grid;
    min-width: 0;
  }
  .roomy .words {
    gap: 0.125rem;
  }
  .two {
    color: var(--over-ink-2);
  }
  .when {
    margin-left: var(--s12);
  }
  /* Large text on a narrow phone: the logo gives its room to the names, which take as many lines as they need. */
  @media (max-width: 19rem) {
    .roomy .art {
      display: none;
    }
    .roomy .words > span {
      white-space: normal;
    }
  }
  @media (hover: hover) {
    a:hover .t-head,
    a:hover .t-title {
      text-decoration: underline;
      text-decoration-thickness: 1px;
      text-underline-offset: 0.2em;
    }
  }
</style>
