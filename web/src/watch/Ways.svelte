<script lang="ts">
  import { house, session } from '../lib/api';
  import { joinLine } from '../lib/actions';
  import type { ConflictOption } from '../lib/api';
  import { player } from '../lib/player';
  import { Button } from '../lib/ui';
  import { stage } from './stage.svelte';

  // What can be done when something does not play: never more than two buttons, the likely one first.
  interface Props {
    small?: boolean;
    onfree: () => void;
  }
  let { small = false, onfree }: Props = $props();
  const f = $derived(player.failure);
  const size = $derived(small ? 's' : 'm');
  const taken = $derived(house.line.state === 'busy' && !house.line.mine && house.line.join ? house.line : undefined);
  const copies = $derived((player.session?.variants?.length ?? 0) > 1);
  const back = $derived(
    player.previous && player.previous.key !== player.card?.key && f?.opening ? player.previous : undefined,
  );
  /** Switching back from the TV stops somebody who cannot be asked: the next press says so. */
  let sure = $state.raw<ConflictOption>();
  $effect(() => {
    void f;
    sure = undefined;
  });
  const resume = () => {
    const c = f?.resume;
    if (c) void player.play(c.play ?? { key: c.key }, { card: c, how: 'still', say: 'Resuming' });
    else player.retry();
  };
</script>

{#if sure}
  <Button kind="primary" {size} onclick={() => (sure = undefined)}>Cancel</Button>
  <Button kind="over" {size} onclick={() => sure && player.take(sure)}>{sure.confirm}</Button>
{:else if f?.options?.length}
  <!-- Another app has the line now. The words and what they do are the server's. -->
  {#each small ? f.options.slice(0, 1) : f.options as o, i (o.id)}
    <Button
      kind={i === 0 ? 'primary' : 'over'}
      {size}
      note={small ? undefined : o.note}
      onclick={() => (o.confirm ? (sure = o) : player.take(o))}
    >
      {o.label}
    </Button>
  {/each}
{:else if f?.code === 'stopped' || f?.code === 'asleep'}
  {#if taken?.card}
    <Button kind="primary" {size} onclick={joinLine}>Join {taken.card.title}</Button>
    {#if session.profile?.kind !== 'kid'}<Button kind="over" {size} onclick={resume}>Switch back</Button>{/if}
  {:else}
    <Button kind="primary" icon="play" {size} onclick={resume}>Resume</Button>
    {#if !small}<Button kind="over" {size} onclick={() => void player.stop()}>Close</Button>{/if}
  {/if}
{:else if f?.code === 'may_be_another'}
  <!-- Another movie under this name, which only an adult can play: asking again brings the same answer. -->
  {#if !small}<Button kind="primary" {size} onclick={() => void player.stop()}>Close</Button>{/if}
{:else}
  <Button kind="primary" {size} onclick={player.retry}>Try again</Button>
  {#if !small}
    {#if f?.code === 'broken' && copies}
      <Button kind="over" {size} onclick={() => (stage.panel = 'quality')}>
        {player.session?.live ? 'Other feeds' : 'Other versions'}
      </Button>
    {:else if f?.free?.length}
      <Button kind="over" {size} onclick={onfree}>See what's available</Button>
    {:else if back}
      <Button kind="over" {size} onclick={() => player.tuneTo(back)}>Back to {back.title}</Button>
    {:else}
      <Button kind="over" {size} onclick={() => void player.stop()}>Close</Button>
    {/if}
  {/if}
{/if}
