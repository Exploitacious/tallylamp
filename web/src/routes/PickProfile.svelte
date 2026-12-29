<script lang="ts">
  import { onMount, tick } from 'svelte';
  import Avatar from '../frame/Avatar.svelte';
  import { Choosing, pinLabel } from '../frame/choose.svelte';
  import { session } from '../lib/api';
  import { focusFirst, keys } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { Button, PinPad, rem, Wordmark } from '../lib/ui';
  import NoticeHost from '../lib/ui/NoticeHost.svelte';

  import Closed from './Closed.svelte';

  const who = new Choosing();
  const people = $derived(session.boot?.profiles ?? []);
  let main = $state<HTMLElement>();
  /** Large text on a phone: at display size the question's long word is broken in two. */
  const small = $derived(innerWidth < 18 * rem());
  onMount(() => {
    // One person and no PIN is no question.
    const [only] = people;
    if (only && people.length === 1 && !only.hasPin && session.state !== 'closed') void who.pick(only);
    if (look.remote) focusFirst(document);
    const off = [
      keys.start(),
      keys.bind('global', {
        back: () => {
          if (!who.asking) return false;
          who.stop();
          return undefined;
        },
      }),
    ];
    return () => off.forEach((f) => f());
  });
  // The pad comes and goes: focus follows, so a remote and a keyboard never lose their place.
  $effect(() => {
    void who.asking;
    if (look.remote && main) void tick().then(() => main && focusFirst(main));
  });
</script>

<main bind:this={main}>
  {#if session.state === 'closed'}
    <Closed />
  {:else if who.asking}
    <div class="ask">
      <Avatar profile={{ ...who.asking, hasPin: false }} size={5} />
      <PinPad label={pinLabel(who.asking)} onpin={who.pin} />
      <Button kind="quiet" onclick={who.stop}>Choose another profile</Button>
    </div>
  {:else}
    <h1 class="t-{small ? 'title' : 'display'}">Who's watching?</h1>
    <div class={['people', { many: people.length > 5 }]} data-nav="grid">
      {#each people as p, i (p.id)}
        <button
          type="button"
          class="t-head"
          data-autofocus={i === 0 ? '' : undefined}
          aria-busy={who.busy === p.id || undefined}
          onclick={() => void who.pick(p)}
        >
          <Avatar profile={p} size={people.length > 5 || look.frame === 'phone' ? 6 : 8} />
          <span class="cut">{p.name}</span>
        </button>
      {/each}
    </div>
  {/if}
  <footer><Wordmark size={1} /></footer>
</main>
<NoticeHost />

<style>
  main {
    /* The mark at the foot is the foot of the page, also where the page is longer than the window. */
    position: relative;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: var(--s48);
    min-height: 100vh;
    min-height: 100dvh;
    padding: var(--s72) var(--gutter);
  }
  h1 {
    text-align: center;
  }
  .people {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--s32);
    max-width: 60rem;
  }
  .many {
    max-width: 44rem;
    gap: var(--s24);
  }
  .people button {
    display: grid;
    justify-items: center;
    gap: var(--s16);
    max-width: 10rem;
    padding: var(--s8);
    border-radius: 2.75rem;
    corner-shape: squircle;
    transition: transform var(--quick) var(--ease);
  }
  .people span {
    max-width: 100%;
  }
  .people button:active {
    transform: scale(0.97);
  }
  :global([data-remote]) .people button:focus {
    transform: scale(var(--lift));
  }
  .people [aria-busy] {
    opacity: 0.6;
  }
  .ask {
    display: grid;
    justify-items: center;
    gap: var(--s16);
  }
  footer {
    position: absolute;
    bottom: var(--s24);
    color: var(--ink-3);
  }
  @media (max-width: 639px) {
    :global(:root:not([data-tv])) .people {
      display: grid;
      grid-template-columns: repeat(2, 8.5rem);
      gap: var(--s16);
    }
  }
  /* Large text: two faces side by side are wider than the phone. */
  @media (max-width: 18rem) {
    :global(:root:not([data-tv])) .people {
      grid-template-columns: minmax(0, 8.5rem);
    }
  }
</style>
