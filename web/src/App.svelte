<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { session } from './lib/api';
  import { look } from './lib/look.svelte';
  import { Button, Wordmark } from './lib/ui';
  import Frame from './frame/Frame.svelte';
  import { router } from './router';

  // What was here last time is on screen before anybody has been asked; who we are now follows.
  session.open();
  onMount(() => {
    const stop = look.start();
    void session.refresh(router.at('home'));
    return stop;
  });
  const gates: Record<string, () => Promise<{ default: import('svelte').Component }>> = {
    setup: () => import('./routes/Setup.svelte'),
    'signed-out': () => import('./routes/SignIn.svelte'),
    'pick-profile': () => import('./routes/PickProfile.svelte'),
  };
  const settling = $derived(session.state === 'ready' && session.settling);
  const gate = $derived(settling ? gates.setup : gates[session.state]);
  const inside = $derived(session.state === 'ready' && !settling);
  // Untracked: starting reads where we are, and every page opened after that would start it again.
  $effect(() => (inside ? untrack(() => router.start()) : undefined));
</script>

{#if inside}
  {#if router.ready}<Frame />{/if}
{:else if gate}
  {#await gate() then m}<m.default />{/await}
{:else}
  <!-- Only the very first visit, or a server that is away, gets here. -->
  <div class="wait">
    <Wordmark lamp={session.problem ? 'unknown' : 'free'} size={2} />
    {#if session.problem}
      <p class="t-body ink-2">{session.problem.message}</p>
      <Button kind="primary" onclick={() => void session.refresh()}>Try again</Button>
    {/if}
  </div>
{/if}

<style>
  .wait {
    display: grid;
    place-content: center;
    justify-items: start;
    gap: var(--s16);
    min-height: 100vh;
    max-width: 26rem;
    margin: 0 auto;
    padding: var(--gutter);
    animation: late 200ms 300ms linear backwards;
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
</style>
