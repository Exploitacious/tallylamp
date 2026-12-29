<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
  import Icon from './Icon.svelte';
  import type { IconName } from './icons';

  interface Props extends Omit<HTMLButtonAttributes, 'children'> {
    /** primary: the one that matters. plain: the rest. quiet: no ground until touched. over: on top of a picture. */
    kind?: 'primary' | 'plain' | 'quiet' | 'over';
    size?: 's' | 'm' | 'l';
    icon?: IconName | undefined;
    /** Seconds inside a skip icon. */
    n?: number | undefined;
    /** A second, smaller line: what else this does. */
    note?: string | undefined;
    /** Makes it a link that looks like a button. */
    href?: string | undefined;
    /** The link leaves the app: it opens beside it. */
    outside?: boolean;
    /** The link saves a file. */
    download?: boolean;
    pressed?: boolean | undefined;
    /** The press is being worked on: it stays readable and stops taking presses. */
    busy?: boolean;
    wide?: boolean;
    children: Snippet;
  }
  let {
    kind = 'plain',
    size = 'm',
    icon,
    n,
    note,
    href,
    outside = false,
    download = false,
    pressed,
    busy = false,
    wide = false,
    children,
    class: more,
    ...rest
  }: Props = $props();
</script>

{#snippet inside()}
  {#if icon}<Icon name={icon} {n} size={size === 's' ? 1.125 : 1.25} />{/if}
  <span class="words">
    <span class="says">{@render children()}</span>
    {#if note}<span class="note t-small">{note}</span>{/if}
  </span>
{/snippet}

{#if href}
  <!-- What is passed besides reaches a link as it does a button: without it a press on one was heard by nobody. -->
  <a
    {...rest as HTMLAnchorAttributes}
    {href}
    class={['button t-label', kind, size, { wide, note, icon }, more]}
    target={outside ? '_blank' : undefined}
    rel={outside ? 'noopener noreferrer' : undefined}
    download={download ? '' : undefined}
  >
    {@render inside()}
  </a>
{:else}
  <button
    type="button"
    class={['button t-label', kind, size, { wide, note, icon, busy }, more]}
    aria-pressed={pressed}
    aria-busy={busy || undefined}
    aria-disabled={busy || undefined}
    {...rest}
    onclick={busy ? undefined : rest.onclick}
  >
    {@render inside()}
  </button>
{/if}

<style>
  .button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--s8);
    max-width: 100%;
    min-height: var(--control);
    padding: var(--s4) var(--s16);
    border-radius: var(--round);
    font-weight: var(--t-button-wt);
    text-align: center;
    user-select: none;
    transition: transform var(--quick) var(--ease);
  }
  .button:active {
    transform: scale(0.975);
  }
  .icon {
    padding-left: var(--s12);
  }
  .s {
    min-height: max(calc(var(--control) - 0.5rem), var(--hit));
    padding-inline: var(--s12);
    gap: 0.375rem;
  }
  .s.icon {
    padding-left: var(--s8);
  }
  .l {
    min-height: calc(var(--control) + 0.5rem);
    padding-inline: 1.375rem;
  }
  .l.icon {
    padding-left: var(--s16);
  }
  .words {
    display: grid;
    min-width: 0;
  }
  /* What a button does is never cut off: where there is no room for one line it takes a second. */
  .says {
    overflow-wrap: break-word;
    text-wrap: balance;
  }
  /* One choice of several under each other: they line up on the left. */
  .wide {
    display: flex;
    justify-content: flex-start;
    width: 100%;
    text-align: left;
  }
  .note {
    opacity: 0.74;
    white-space: normal;
  }
  .button.note {
    opacity: 1;
    padding-block: 0.5rem;
    text-align: left;
  }

  .primary {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .plain {
    background: var(--glass-2);
  }
  .plain[aria-pressed='true'] {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .quiet {
    color: var(--ink-2);
  }
  .over {
    background: var(--over);
    color: var(--over-ink);
  }
  .busy {
    cursor: progress;
  }
  .busy .words {
    opacity: 0.6;
  }
  .button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  /*
   * A main button that cannot be pressed yet steps back. Faded white is still the brightest thing on a dark page, so it
   * takes the ground of a plain button and quiet ink instead.
   */
  .primary:disabled {
    background: var(--glass-2);
    color: var(--ink-3);
    opacity: 1;
  }
  @media (hover: hover) {
    .primary:not(:disabled):hover {
      background: var(--ink-hover);
    }
    .plain:not([aria-pressed='true'], :disabled):hover {
      background: var(--glass-3);
    }
    .quiet:not(:disabled):hover {
      background: var(--glass-2);
      color: var(--ink-1);
    }
    .over:hover {
      background: var(--over-solid);
    }
  }
</style>
