<script lang="ts">
  import type { HTMLButtonAttributes } from 'svelte/elements';
  import Icon from './Icon.svelte';
  import type { IconName } from './icons';
  import { tip } from './tip.svelte';

  interface Props extends HTMLButtonAttributes {
    icon: IconName;
    /** What it does, in words: the tooltip and the name a screen reader says. */
    label: string;
    /** The key that does the same, shown in the tooltip. */
    hint?: string | undefined;
    kind?: 'quiet' | 'plain' | 'over' | 'bare';
    size?: 's' | 'm' | 'l';
    n?: number | undefined;
    pressed?: boolean | undefined;
  }
  let { icon, label, hint, kind = 'quiet', size = 'm', n, pressed, class: more, ...rest }: Props = $props();
</script>

<button
  type="button"
  class={['ib', kind, size, more]}
  aria-label={label}
  aria-pressed={pressed}
  {@attach tip(() => label, hint)}
  {...rest}
>
  <Icon name={icon} {n} size={size === 'l' ? 1.75 : size === 's' ? 1.125 : 1.375} />
</button>

<style>
  .ib {
    position: relative;
    display: inline-grid;
    place-items: center;
    flex: none;
    width: var(--control);
    height: var(--control);
    border-radius: var(--round);
    color: var(--ink-2);
    transition: transform var(--quick) var(--ease);
  }
  .ib:active {
    transform: scale(0.94);
  }
  .s {
    width: calc(var(--control) - 0.5rem);
    height: calc(var(--control) - 0.5rem);
  }
  .l {
    width: calc(var(--control) + 0.75rem);
    height: calc(var(--control) + 0.75rem);
  }
  /* Small ones still have room for a finger. */
  @media (hover: none) {
    .s::after {
      content: '';
      position: absolute;
      inset: -0.25rem;
    }
  }
  .plain {
    background: var(--glass-2);
    color: var(--ink-1);
  }
  .over {
    background: var(--over);
    color: var(--over-ink);
  }
  .bare {
    color: inherit;
  }
  .ib[aria-pressed='true'] {
    color: var(--ink-1);
  }
  .over[aria-pressed='true'] {
    color: var(--over-ink);
  }
  .ib:disabled {
    opacity: 0.4;
    cursor: default;
  }
  @media (hover: hover) {
    .quiet:hover {
      background: var(--glass-2);
      color: var(--ink-1);
    }
    .plain:hover {
      background: var(--glass-3);
    }
    .over:hover {
      background: var(--over-solid);
    }
  }
</style>
