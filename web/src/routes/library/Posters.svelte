<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { marks, type Card } from '../../lib/api';
  import { many } from '../../lib/format/words';
  import { toldApart } from './places';
  import { look } from '../../lib/look.svelte';
  import { Button, Chips, EmptyState, PosterCard, Select, VirtualGrid } from '../../lib/ui';
  import { router } from '../../router';
  import Head from './Head.svelte';

  /** The watchlist, and what is saved on the server: a wall that can be put in another order. */
  interface Props {
    title: string;
    name: string;
    cards: Card[];
    /** Cards leave the wall when they are taken off the watchlist. */
    listed?: boolean;
    /** One line that says what this place is good for. */
    about?: string;
    empty: { title: string; say: string; icon: 'plus' | 'inHouse' };
    /** What else the page keeps: with it the wall is never called empty. */
    others?: number;
    /** What one of those is called, to count them beside the titles. */
    other?: string;
    tools?: Snippet;
    above?: Snippet;
  }
  let { title, name, cards, listed = false, about, empty, others = 0, other, tools, above }: Props = $props();

  type Kind = 'all' | 'film' | 'show' | 'episode' | 'recording' | 'unseen';
  type Sort = 'added' | 'title' | 'year' | 'rating';
  const kept = untrack(() => router.remember(`wall:${name}`, (): { kind: Kind; sort: Sort } => ({ kind, sort })));
  let kind = $state<Kind>(kept?.kind ?? 'all');
  let sort = $state<Sort>(kept?.sort ?? 'added');

  const here = $derived(cards.filter((c) => !listed || marks.listed({ key: c.key, listed: true })));
  const plain = (t: string) => t.replace(/^(?:the|an?)\s+/i, '');
  const shown = $derived.by(() => {
    const some = here.filter((c) => kind === 'all' || (kind === 'unseen' ? !marks.seen(c) : c.kind === kind));
    if (sort === 'title') some.sort((a, b) => plain(a.title).localeCompare(plain(b.title)));
    else if (sort === 'year') some.sort((a, b) => (b.year ?? 0) - (a.year ?? 0));
    else if (sort === 'rating') some.sort((a, b) => (b.rating ?? 0) - (a.rating ?? 0));
    return some;
  });
  const n = (k: Kind) => here.filter((c) => (k === 'unseen' ? !marks.seen(c) : c.kind === k)).length;
  /** On a phone three posters stand in a row, and a saved show's name alone is longer than one of them. */
  const phone = $derived(look.frame === 'phone');
  const chips = $derived(
    (
      [
        { value: 'all', label: 'Everything', count: here.length },
        { value: 'film', label: 'Movies', count: n('film') },
        { value: 'show', label: 'Shows', count: n('show') },
        { value: 'episode', label: 'Episodes', count: n('episode') },
        { value: 'recording', label: 'Recordings', count: n('recording') },
        { value: 'unseen', label: 'Unwatched', count: n('unseen') },
      ] as { value: Kind; label: string; count: number }[]
    ).filter((c) => c.value === kind || (c.count > 0 && (c.value === 'all' || c.count < here.length))),
  );
</script>

<Head
  {title}
  note={[here.length ? many(here.length, 'title') : '', other && others ? many(others, other) : '']
    .filter(Boolean)
    .join(', ') || undefined}
>
  {#if here.length > 3}
    <Select
      inline
      label="Sort"
      bind:value={sort}
      options={[
        { value: 'added', label: 'Recently added' },
        { value: 'title', label: 'A to Z' },
        { value: 'year', label: 'Year' },
        { value: 'rating', label: 'Rating' },
      ]}
    />
  {/if}
  {@render tools?.()}
</Head>
{@render above?.()}
{#if about && here.length}<p class="about t-body ink-2">{about}</p>{/if}
{#if chips.length > 1}<div class="chips">
    <Chips label="Filter" {chips} value={kind} onchange={(k) => (kind = k)} />
  </div>{/if}
{#if shown.length}
  {#key `${kind} ${sort}`}
    <VirtualGrid label={title} {name} total={shown.length} get={(i) => shown[i]} foot={phone ? 4.5 : 3}>
      {#snippet item(card, x)}
        {#if card}<PosterCard card={toldApart(card)} width={x.width} tabindex={x.tabindex} twoLines={phone} />{/if}
      {/snippet}
    </VirtualGrid>
  {/key}
{:else if !here.length && !others}
  <EmptyState title={empty.title} say={empty.say} icon={empty.icon}>
    <Button kind="primary" href={router.href('movies')}>Browse movies</Button>
    <Button href={router.href('shows')}>Browse shows</Button>
  </EmptyState>
{/if}

<style>
  .about {
    max-width: 40rem;
    margin: -0.5rem 0 var(--s16);
  }
  .chips {
    margin-bottom: var(--s16);
  }
</style>
