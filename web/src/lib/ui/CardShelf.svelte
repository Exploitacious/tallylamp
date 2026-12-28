<script lang="ts">
  import { marks, type Card, type Row } from '../api';
  import { cardId } from '../format/onair';
  import { look } from '../look.svelte';
  import { router } from '../../router';
  import CardView, { SHAPES, type Shape } from './CardView.svelte';
  import type { MenuItems } from './menu.svelte';
  import Shelf from './Shelf.svelte';

  interface Props {
    /** A row as the server sends it. */
    row: Row;
    /** Above the fold: its pictures are asked for first. */
    eager?: boolean;
    /** The top of the page: drawn before any other shelf. */
    first?: boolean;
    menu?: (card: Card) => MenuItems;
    /** Cards this many times their usual width: the first row of a page. */
    scale?: number;
    /** A quiet line beside the title. */
    note?: string | undefined;
  }
  let { row, eager = false, first = false, menu, note, scale = 1 }: Props = $props();
  const shape = $derived(SHAPES[row.shape as Shape] ?? SHAPES.poster);
  const width = $derived(scale * (look.frame === 'phone' ? shape.narrow : shape.wide));
  // Under a picture: a gap, a line of label, a hair, a line of small. In rem, by the lines of styles/tokens.css.
  const under = $derived({ tv: 4.09, desktop: 3.32, phone: 3.38 }[look.frame]);
  // A tile with its words inside (ChannelTile, EventTile).
  const tile = $derived(look.tv ? 9.5 : 8.25);
  const height = $derived(
    row.shape === 'poster' ? width * 1.5 + under : row.shape === 'wide' ? width * 0.5625 + under : tile,
  );
  /**
   * What was just put away is gone from the row at once, before the server has answered. And nothing stands in it twice, as
   * the next game of two teams somebody follows does when they play each other.
   */
  const cards = $derived(
    [...new Map(row.cards.map((c) => [cardId(c), c])).values()].filter(
      (c) => marks.taste(c) !== 'less' && !(row.id === 'continue' && marks.removed(c.key)),
    ),
  );
</script>

<Shelf
  title={row.title}
  href={row.more ? router.path(row.more) : undefined}
  items={cards}
  {width}
  gap={shape.gap}
  key={cardId}
  name={row.id}
  {note}
  {height}
  {first}
>
  {#snippet item(card, x)}
    <CardView
      {card}
      shape={row.shape}
      width={x.width}
      tabindex={x.tabindex}
      eager={eager && x.index < 8}
      menu={menu && (() => menu(card))}
    />
  {/snippet}
</Shelf>
