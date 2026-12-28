<script lang="ts">
  import { flushSync, tick, untrack } from 'svelte';
  import { again } from '../lib/again';
  import { keyboard } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { finder } from '../lib/search/finder.svelte';
  import { IconButton } from '../lib/ui';
  import { router } from '../router';
  import SearchField from './SearchField.svelte';

  /**
   * Search over whatever page is open. The field is here, ready in the same moment as the key that opened it; what it finds is drawn
   * by a part that has usually loaded long before.
   */
  const panel = () => import('../routes/search/SearchPanel.svelte');
  const pad = () => import('../routes/search/LetterPad.svelte');
  let { missed }: { missed: () => void } = $props();
  /** A part that does not come closes the search and says so: an empty sheet told nobody anything. */
  const come = <M,>(load: () => Promise<M>): Promise<M> =>
    again(load).catch((err: unknown) => {
      console.warn('search', err);
      finder.hide();
      missed();
      return new Promise<never>(() => {}); // its block is gone with the search
    });

  let box = $state<HTMLDialogElement>();
  let field = $state<HTMLInputElement>();
  /** A television without a keyboard gets letters to press. */
  const letters = $derived(look.tv && !keyboard.seen);
  let system = $state(false);
  let back: HTMLElement | null = null;

  $effect(() => {
    const el = box;
    if (el) return untrack(() => opened(el));
  });
  function opened(el: HTMLDialogElement) {
    const at = router.entryId;
    const drop = router.pushLayer(() => finder.hide());
    back = document.activeElement as HTMLElement | null;
    el.showModal();
    if (field) {
      field.focus();
      field.select();
    } // else the letters take the focus when they are here
    return () => {
      drop();
      system = false;
      // Back to what had focus, when the page under it is still the same one.
      if (back?.isConnected && router.entryId === at) back.focus({ preventScroll: true });
    };
  }

  /** Typing goes on from anywhere: a letter on a result belongs in the field. */
  function typed(e: KeyboardEvent) {
    if (e.defaultPrevented || e.isComposing) return;
    if ((e.key === '/' && e.target !== field) || (e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey))) {
      e.preventDefault();
      field?.focus();
      field?.select();
      return;
    }
    if (e.target === field || e.ctrlKey || e.metaKey || e.altKey) return;
    const letter = e.key.length === 1 && e.key !== ' ' && e.key !== '.' && e.key !== '?';
    if (!letter && e.key !== 'Backspace') return;
    e.preventDefault();
    const digit = /^\d$/.test(e.key);
    if (!digit) keyboard.note();
    flushSync(() => finder.type(letter ? finder.q + e.key : finder.q.slice(0, -1)));
    if (!field) return; // a remote with digits and no letters
    field.focus();
    field.setSelectionRange(finder.q.length, finder.q.length);
  }
</script>

{#if finder.open}
  <dialog
    bind:this={box}
    class={['finder', look.frame, { letters }]}
    data-layer
    aria-label="Search"
    tabindex="-1"
    oncancel={(e) => (e.preventDefault(), finder.hide())}
    onclick={(e) => e.target === box && finder.hide()}
    onkeydown={typed}
  >
    <div class="in">
      {#if letters && !system}
        {#await come(pad) then m}
          <m.default
            onsystem={() => {
              system = true;
              void tick().then(() => field?.focus());
            }}
          />
        {/await}
      {:else}
        <header>
          {#if look.frame === 'phone'}
            <IconButton icon="back" label="Back" kind="bare" onclick={() => finder.hide()} />
          {/if}
          <SearchField bind:el={field} onescape={() => finder.hide()} />
        </header>
      {/if}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="body" ontouchmove={() => field?.blur()}>
        {#await come(panel) then m}<m.default />{/await}
      </div>
    </div>
  </dialog>
{/if}

<style>
  .finder {
    position: fixed;
    inset: 0.625rem 0 auto;
    width: min(66rem, calc(100vw - 2 * var(--gutter)));
    max-width: none;
    /* One height for every answer: the sheet does not breathe while a person types. */
    height: min(47rem, calc(100vh - 1.25rem));
    max-height: none;
    margin: 0 auto;
    padding: 0;
    border: 0;
    border-radius: var(--sheet);
    background: var(--glass-1);
    color: var(--ink-1);
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
    outline: none !important;
    overflow: hidden;
    animation: arrive 160ms var(--ease);
  }
  .finder::backdrop {
    background: var(--veil);
    animation: fade 160ms linear;
  }
  .in {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  header {
    display: flex;
    align-items: center;
    flex: none;
    padding: 0 var(--s12) 0 var(--s24);
    box-shadow: 0 1px var(--line-1);
  }
  .body {
    flex: 1;
    min-height: 0;
    padding: var(--s16) var(--s16) var(--s24);
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
  }

  .phone {
    inset: 0;
    width: 100%;
    height: 100vh;
    height: 100dvh;
    margin: 0;
    border-radius: 0;
    background: var(--glass-0);
    box-shadow: none;
    padding-top: env(safe-area-inset-top, 0px);
  }
  .phone header {
    padding: 0 var(--s8) 0 var(--s4);
  }
  /* The way back keeps to a finger's width, for what is typed beside it. */
  @media (max-width: 19rem) {
    .phone header > :global(.ib) {
      width: 44px;
    }
  }
  .phone .body {
    padding: var(--s12) var(--s8) 45vh; /* the last answer can be pulled above the keyboard */
  }

  .tv {
    inset: 0;
    width: 100%;
    height: 100vh;
    margin: 0;
    border-radius: 0;
    background: var(--glass-0);
    box-shadow: none;
  }
  .tv header {
    padding: 1.5rem var(--gutter) 0.5rem;
    box-shadow: none;
  }
  .tv .body {
    padding: var(--s16) calc(var(--gutter) - var(--s8)) 1.8334rem;
    scrollbar-width: none;
  }
  .letters .in {
    display: grid;
    grid-template-columns: 19rem minmax(0, 1fr);
  }
  .letters .body {
    padding-top: 1.8334rem;
  }

  @keyframes arrive {
    from {
      opacity: 0;
      transform: translateY(-0.5rem);
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .finder {
      animation-name: fade;
    }
  }
</style>
