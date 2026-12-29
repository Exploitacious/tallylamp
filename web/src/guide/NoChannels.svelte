<script lang="ts">
  import { data } from '../lib/api';
  import { Button, EmptyState } from '../lib/ui';
  import { router } from '../router';

  /**
   * The guide has no row to show: what is missing, as far as is known, and the way on. The grid and the list of a phone say it
   * the same way. Only for a list the server has just said is empty (GuideSource.confirmed).
   */
  interface Props {
    scope: string;
    /** What was typed into the filter. */
    q: string;
    /** How a channel becomes a favorite on this screen. */
    star: string;
    onpick: (id: string) => void;
    onclear?: () => void;
  }
  let { scope, q, star, onpick, onclear }: Props = $props();
  const scopes = data.scopes();
  const has = (id: string) => !!scopes.data?.some((s) => s.id === id && s.count > 0);
  /** Their own channels are those in their languages: with none of those, the others are where to go. */
  const elsewhere = $derived(scope === 'mine' && has('other-languages'));
</script>

{#if q}
  <EmptyState title="No matching channels" say="Search covers everything your provider offers." icon="search">
    <Button kind="primary" onclick={() => router.go(router.href('search', {}, { q }))}>Search for “{q}”</Button>
    {#if onclear}<Button onclick={onclear}>Clear filter</Button>{/if}
  </EmptyState>
{:else if scope === 'fav'}
  <EmptyState title="No favorite channels" say={star} icon="star">
    <Button kind="primary" onclick={() => onpick('mine')}>Go to My channels</Button>
  </EmptyState>
{:else if scope.startsWith('list:')}
  <EmptyState title="This list is empty" say="Open a channel's menu and choose Add to list." icon="plus">
    <Button kind="primary" onclick={() => onpick('mine')}>Go to My channels</Button>
  </EmptyState>
{:else if elsewhere}
  <EmptyState title="No channels in your languages" say="Your provider has channels in other languages." icon="tv">
    <Button kind="primary" onclick={() => onpick('other-languages')}>Show other languages</Button>
  </EmptyState>
{:else}
  <EmptyState title="No channels here" say="This list has no channels right now." icon="tv">
    {#if scope !== 'mine'}
      <Button kind="primary" onclick={() => onpick('mine')}>Go to My channels</Button>
    {:else if has('all')}
      <Button kind="primary" onclick={() => onpick('all')}>Show all channels</Button>
    {/if}
  </EmptyState>
{/if}
