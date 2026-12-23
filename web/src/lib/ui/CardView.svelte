<script lang="ts" module>
  import type { Card } from '../api';

  /** How wide a card of each shelf shape is, in rem. Phones get their own. */
  export const SHAPES = {
    poster: { wide: 10.5, narrow: 7.25, gap: 1 },
    wide: { wide: 18, narrow: 14.5, gap: 1 },
    channel: { wide: 14.75, narrow: 13.5, gap: 0.75 },
    event: { wide: 17, narrow: 15, gap: 0.75 },
  } as const;
  export type Shape = keyof typeof SHAPES;

  /** The shape a card asks for when its shelf does not say. */
  export function shapeOf(card: Card): Shape {
    if (card.kind === 'channel') return 'channel';
    if (card.kind === 'event') return 'event';
    return card.kind === 'film' || card.kind === 'show' ? 'poster' : 'wide';
  }
</script>

<script lang="ts">
  import ChannelTile from './ChannelTile.svelte';
  import EventTile from './EventTile.svelte';
  import type { MenuItems } from './menu.svelte';
  import PosterCard from './PosterCard.svelte';
  import WideCard from './WideCard.svelte';

  interface Props {
    /** Any card the server sends, drawn the way its kind and its shelf ask for. */
    card: Card;
    shape?: string | undefined;
    /** Shown width in CSS pixels, for the image. */
    width?: number;
    eager?: boolean;
    menu?: () => MenuItems;
    tabindex?: number;
  }
  let { card, shape, width, eager, menu, tabindex }: Props = $props();
  // A channel or a game in a mixed row keeps its own shape: a poster of it does not exist.
  const as = $derived(card.kind === 'channel' || card.kind === 'event' ? shapeOf(card) : (shape ?? shapeOf(card)));
</script>

{#if as === 'channel'}
  <ChannelTile {card} {menu} {tabindex} />
{:else if as === 'event'}
  <EventTile event={card} {menu} {tabindex} />
{:else if as === 'poster'}
  <PosterCard {card} {width} {eager} {menu} {tabindex} />
{:else}
  <WideCard {card} {width} {eager} {menu} {tabindex} />
{/if}
