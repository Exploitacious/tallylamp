<script lang="ts">
  import { finder } from '../lib/search/finder.svelte';
  import { navHost, focusFirst } from '../lib/focus';
  import { Icon, IconButton } from '../lib/ui';

  interface Props {
    el?: HTMLInputElement | undefined;
    /** What Esc does. Without it, Esc empties the field. */
    onescape?: (() => void) | undefined;
    /** On a page: it looks like a field. Over a page the whole top of the sheet is the field. */
    boxed?: boolean;
  }
  let { el = $bindable(), onescape, boxed = false }: Props = $props();

  function keyed(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      void finder.enter(e.shiftKey);
    } else if (e.key === 'Escape') {
      if (onescape) {
        e.preventDefault();
        onescape();
      } else if (finder.q) {
        e.preventDefault();
        finder.type('');
      }
    }
  }
  /** Down goes to the best answer, wherever its buttons stand. */
  const host = {
    move(dir: string) {
      const list = dir === 'down' && document.querySelector('[data-results]');
      return !!list && focusFirst(list);
    },
  };
</script>

<label class={['field', { boxed }]} {@attach navHost(host)}>
  <span class="lead"><Icon name={finder.command ? 'keyboard' : 'search'} size={1.375} /></span>
  <span class="vh">Search channels, games, movies, shows and people</span>
  <input
    bind:this={el}
    value={finder.q}
    class="t-head"
    type="search"
    name="q"
    placeholder="Channels, games, movies, people"
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
    enterkeyhint="go"
    aria-controls="results"
    oninput={(e) => finder.type(e.currentTarget.value)}
    onkeydown={keyed}
  />
  {#if finder.slow}<span class="slow t-small ink-2">Still searching…</span>{/if}
  {#if finder.q}
    <IconButton icon="close" label="Clear" size="s" tabindex={-1} onclick={() => (finder.type(''), el?.focus())} />
  {/if}
</label>

<style>
  .field {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s12);
    min-width: 0;
    height: 3.5rem;
    color: var(--ink-1);
    cursor: text;
  }
  .lead {
    color: var(--ink-2);
  }
  .boxed {
    padding: 0 var(--s8) 0 var(--s16);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  .boxed:focus-within {
    outline: var(--focus) solid var(--ink-1);
  }
  input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    outline: none !important;
    appearance: none;
  }
  input::placeholder {
    color: var(--ink-3);
    opacity: 1;
  }
  input::-webkit-search-cancel-button {
    display: none;
  }
  .slow {
    flex: none;
  }
  /* Large text on a narrow phone: the magnifier gives its room to what was typed, and the rest closes up. */
  @media (max-width: 19rem) {
    .lead {
      display: none;
    }
    .field {
      gap: var(--s4);
    }
    .boxed {
      padding-inline: var(--s12) var(--s4);
    }
    .field > :global(.ib) {
      width: 44px;
    }
  }
</style>
