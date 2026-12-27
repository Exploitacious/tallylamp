<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { again } from './lib/again';
  import { session } from './lib/api';
  import { look } from './lib/look.svelte';
  import { Button, EmptyState, Wordmark } from './lib/ui';
  import { loadLatest } from './lib/update';
  import Frame from './frame/Frame.svelte';
  import { router } from './router';

  // What was here last time is on screen before anybody has been asked; who we are now follows.
  session.open();
  /** Opened at home, the app may go straight on to the channel that was last watched here (lib/resume.ts). */
  async function come() {
    const home = router.at('home');
    await session.refresh(home);
    if (!home || session.problem || !session.prefs.resumeLive) return;
    const { openLast } = await import('./lib/resume'); // only for who wants it: the first script is at its budget
    await tick(); // the router has started
    openLast(session.boot, (key) => router.go(router.href('watch', { key })));
  }
  onMount(() => {
    const stop = look.start();
    void come();
    return stop;
  });
  const pick = () => import('./routes/PickProfile.svelte');
  const gates: Record<string, () => Promise<{ default: import('svelte').Component }>> = {
    setup: () => import('./routes/Setup.svelte'),
    'signed-out': () => import('./routes/SignIn.svelte'),
    'pick-profile': pick,
    closed: pick, // the same page, for a grown-up's PIN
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
  {#await again(gate) then m}<m.default />{:catch}
    <!-- Nothing else is on screen yet: without this it stayed empty. -->
    <EmptyState
      title="This page didn't load"
      say="The connection dropped, or a new version just arrived."
      icon="refresh"
    >
      <Button kind="primary" onclick={() => void loadLatest()}>Load it again</Button>
    </EmptyState>
  {/await}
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
