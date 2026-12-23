<script lang="ts">
  interface Props {
    /** A key as the key map writes it: "k", "Mod+k", "ArrowLeft". */
    keys: string;
  }
  let { keys }: Props = $props();
  const mac = /mac|iphone|ipad/i.test(navigator.userAgent);
  const WORDS: Record<string, string> = {
    Mod: mac ? '⌘' : 'Ctrl',
    ArrowLeft: '←',
    ArrowRight: '→',
    ArrowUp: '↑',
    ArrowDown: '↓',
    Escape: 'Esc',
    PageUp: 'Page up',
    PageDown: 'Page down',
    ContextMenu: 'Menu',
  };
  const parts = $derived(
    (keys === 'Enter+Shift' ? 'Shift+Enter' : keys)
      .split('+')
      .map((k) => WORDS[k] ?? (k.length === 1 ? k.toUpperCase() : k)),
  );
</script>

<span class="keys">
  {#each parts as part, i (i)}<kbd class="t-small num">{part}</kbd>{/each}
</span>

<style>
  .keys {
    display: inline-flex;
    gap: 0.1875rem;
  }
  kbd {
    display: inline-grid;
    place-items: center;
    min-width: 1.25rem;
    height: 1.25rem;
    padding: 0 0.3125rem;
    border-radius: var(--cell);
    box-shadow: inset 0 0 0 1px var(--line-2);
    color: var(--ink-2);
    font-family: inherit;
  }
</style>
