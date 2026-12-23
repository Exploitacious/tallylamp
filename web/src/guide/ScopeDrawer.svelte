<script lang="ts">
  import { untrack } from 'svelte';
  import type { Scope } from '../lib/api';
  import { focusFirst, navHost } from '../lib/focus';
  import { router } from '../router';
  import Rail from './Rail.svelte';

  /** The scopes on a television: they come in from the left edge, over the channels, and Back or Right puts them away. */
  interface Props {
    open: boolean;
    value: string;
    onpick: (id: string) => void;
    onlist: (list?: Scope) => void;
    ondrop: (list: Scope) => void;
    /** Closed without a choice: the ring goes back to the grid. */
    onaway: () => void;
  }
  let { open = $bindable(), value, onpick, onlist, ondrop, onaway }: Props = $props();
  let box = $state<HTMLElement>();
  let drop: (() => void) | undefined;

  $effect(() => {
    if (!open) return;
    untrack(() => {
      drop = router.pushLayer(() => {
        drop = undefined;
        open = false;
        onaway();
      });
      queueMicrotask(() => {
        const here = box?.querySelector<HTMLElement>('[aria-current]');
        if (here) {
          here.focus({ preventScroll: true });
          here.scrollIntoView({ block: 'center' });
        } else if (box) focusFirst(box);
      });
    });
    return () => {
      drop?.();
      drop = undefined;
    };
  });
  const host = {
    move: (dir: string) => {
      if (dir !== 'right') return false;
      open = false;
      onaway();
      return true;
    },
  };
</script>

{#if open}
  <div bind:this={box} class="drawer" role="dialog" aria-label="Channels" data-layer data-fixed {@attach navHost(host)}>
    <Rail {value} {onpick} {onlist} {ondrop} />
  </div>
{/if}

<style>
  .drawer {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 50;
    width: 20rem;
    padding: 1.8334rem 0;
    background: var(--glass-1);
    box-shadow:
      var(--shadow),
      1px 0 var(--line-1);
    animation: slide var(--calm) var(--ease);
  }
  @keyframes slide {
    from {
      transform: translateX(-100%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .drawer {
      animation-name: fade;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
</style>
