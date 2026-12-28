<script lang="ts">
  import { playCard } from '../lib/actions';
  import { marks, type Card } from '../lib/api';
  import { CardShelf, shapeOf, type MenuItems } from '../lib/ui';

  /** What plays right now without the line. Channels and movies stand in rows of their own: each has its own shape. */
  interface Props {
    cards: readonly Card[];
    title: string;
    onplay: () => void;
  }
  let { cards, title, onplay }: Props = $props();
  /** Play, and what the buttons on a tile do, for whoever has only its menu. Nothing that would lead away from the sheet. */
  const items = (c: Card): MenuItems => {
    const fav = marks.fav(c);
    const listed = marks.listed(c);
    return [
      { label: 'Play', icon: 'play', run: () => (onplay(), playCard(c)) },
      c.kind === 'channel' && {
        label: fav ? 'Remove from favorites' : 'Add to favorites',
        icon: fav ? 'starOn' : 'star',
        run: () => marks.setFavorite(c.key, !fav, c.title),
      },
      (c.kind === 'film' || c.kind === 'show') && {
        label: listed ? 'Remove from watchlist' : 'Add to watchlist',
        icon: listed ? 'check' : 'plus',
        run: () => marks.setListed(c.key, !listed, c.title),
      },
    ];
  };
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
    menu={items}
  />
{/each}
