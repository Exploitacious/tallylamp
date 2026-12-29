<script lang="ts">
  import { data, invalidate, notices, type Card, type ChannelDetail } from '../lib/api';
  import { Button, EmptyState, Field, Pending, Plate, Sheet, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';
  import { router } from '../router';
  import { later } from '../lib/api/later';

  /** A correction: this channel is another one we did not recognize. Its rows move there. */
  interface Props {
    open: boolean;
    c: ChannelDetail;
  }
  let { open = $bindable(), c }: Props = $props();

  let words = $state('');
  let q = $state('');
  let to = $state.raw<Card>();
  let busy = $state(false);
  $effect(() => {
    const next = words.trim();
    const wait = setTimeout(() => (q = next), 120);
    return () => clearTimeout(wait);
  });
  $effect(() => {
    if (!open) return;
    words = q = '';
    to = undefined;
  });
  const answer = $derived(open && q ? data.search(q, true) : undefined);
  const found = $derived(
    (answer?.data?.groups.find((g) => g.id === 'channels')?.cards ?? []).filter((x) => x.key !== c.card.key),
  );

  const pending = new Pending();
  const join = () => void (to && !busy && pending.track(send(to)));
  async function send(to: Card): Promise<boolean> {
    busy = true;
    try {
      // What was said of splitting one of them off is no longer so.
      notices.withdraw([`regroup/${c.card.key}`]);
      for (const v of c.channel.variants)
        await later.regroup('channels', { source: v.source, verb: 'join', key: to.key });
      invalidate('channel', 'guide', 'scopes', 'home', 'library', 'search');
      notices.say(`${c.card.title} is now a feed of ${to.title}.`, { kind: 'good' });
      open = false;
      router.go(router.href('channel', { key: to.key }), { replace: true });
      return true;
    } catch (err) {
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
</script>

<Sheet bind:open title="Merge with another channel" size="s" settle={pending.settle}>
  <div class="all">
    <p class="t-body ink-2">
      {c.card.title} becomes one of the feeds of the channel you choose. Its favorites and recordings move with it.
    </p>
    <Field bind:value={words} label="Channel" quiet icon="search" placeholder="Search channels" clear data-autofocus />
    {#if found.length}
      <div class="list" role="radiogroup" aria-label="Channels" data-nav="list">
        {#each found as x (x.key)}
          <button type="button" class="one" role="radio" aria-checked={to?.key === x.key} onclick={() => (to = x)}>
            <Plate name={x.title} logo={x.logo} plate={x.plate} hue={x.hue} width={3.25} />
            <span class="t-label cut">{x.title}</span>
            {#if x.number}<span class="t-small num ink-3">{x.number}</span>{/if}
          </button>
        {/each}
      </div>
    {:else if answer?.data}
      <EmptyState small title="No matching channels" say="Try part of the name." />
    {:else if answer?.error}
      <Unread title="Search failed" why={answer.error.message} busy={answer.busy} again={() => answer.refresh()} />
    {:else if answer}
      <Skeleton w="60%" />
    {/if}
  </div>
  {#snippet actions()}
    <Button onclick={() => (open = false)}>Cancel</Button>
    <Button kind="primary" disabled={!to} {busy} onclick={join}>
      {to ? `Merge with ${to.title}` : 'Merge'}
    </Button>
  {/snippet}
</Sheet>

<style>
  .all {
    display: grid;
    gap: var(--s16);
    min-height: 18rem;
    align-content: start;
  }
  .list {
    display: grid;
    margin: 0 calc(-1 * var(--s8));
  }
  .one {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: calc(var(--control) + 0.5rem);
    padding: 0.25rem var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .one > :nth-child(2) {
    flex: 1;
  }
  .one[aria-checked='true'] {
    background: var(--glass-3);
  }
  @media (hover: hover) {
    .one:not([aria-checked='true']):hover {
      background: var(--glass-2);
    }
  }
</style>
