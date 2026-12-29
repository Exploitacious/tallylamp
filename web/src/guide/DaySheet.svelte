<script lang="ts">
  import { data } from '../lib/api';
  import type { Program } from '../lib/api/model';
  import type { On } from '../lib/guide/programs.svelte';
  import { Button, EmptyState, Sheet, Skeleton } from '../lib/ui';
  import { router } from '../router';
  import Unread from '../lib/ui/Unread.svelte';
  import Schedule from './Schedule.svelte';

  /** One channel's day in a sheet: what is over above, what comes below. */
  interface Props {
    open: boolean;
    on: On | undefined;
    onabout: (on: On, p: Program) => void;
    onplay: () => void;
  }
  let { open = $bindable(), on, onabout, onplay }: Props = $props();
  const answer = $derived(open && on ? data.channel(on.key) : undefined);
</script>

<Sheet bind:open title={on?.name ?? 'Channel'}>
  {#if on && answer?.data}
    {#if answer.data.schedule.length}
      <Schedule
        {on}
        list={answer.data.schedule}
        inside
        onplay={() => {
          onplay();
          open = false;
        }}
        onabout={(p) => onabout(on, p)}
      />
    {:else}
      <EmptyState
        small
        title="No program information"
        say="The guide has no listings for this channel. You can still watch it."
      />
    {/if}
  {:else if answer?.error}
    <Unread
      title="Couldn't load the schedule"
      why={answer.error.message}
      busy={answer.busy}
      again={() => answer.refresh()}
    />
  {:else}
    {#each [0, 1, 2, 3, 4, 5] as i (i)}<p class="wait"><Skeleton w="{9 + ((i * 5) % 7)}rem" /></p>{/each}
  {/if}
  {#snippet actions()}
    {#if on}<Button onclick={() => router.go(router.href('channel', { key: on.key }))}>Open channel</Button>{/if}
  {/snippet}
</Sheet>

<style>
  .wait {
    padding: 1rem 0;
  }
</style>
