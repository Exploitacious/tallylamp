<script lang="ts">
  import { playCard } from '../lib/actions';
  import type { Card } from '../lib/api';
  import { CardShelf, shapeOf } from '../lib/ui';

  /** What plays right now without the line. Channels and movies stand in rows of their own: each has its own shape. */
  interface Props {
    cards: readonly Card[];
    title: string;
    onplay: () => void;
  }
  let { cards, title, onplay }: Props = $props();
  const rows = $derived(
    (['channel', 'event', 'poster', 'wide'] as const)
      .map((shape) => ({ shape, cards: cards.filter((c) => shapeOf(c) === shape) }))
      .filter((r) => r.cards.length),
  );
</script>

{#each rows as r, i (r.shape)}
  <CardShelf
    row={{ id: `free-${r.shape}`, title: i ? 'More available now' : title, shape: r.shape, cards: r.cards }}
    first
    menu={(c) => [{ label: 'Play', icon: 'play', run: () => (onplay(), playCard(c)) }]}
  />
{/each}
