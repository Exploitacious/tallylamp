<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  /**
   * One setting: its name, under it what it changes, and its control. Beside each other where there is room. Where there is
   * not (a phone, a narrow sheet) the control goes below at full width, except a switch, which stays on the line of its
   * name. Switch, Select, Stepper and a setting that is a button are all this row, so they cannot look different.
   */
  interface Props extends HTMLButtonAttributes {
    label: string;
    /** What it changes for the person, in a sentence or two. Left out where the name says it all. */
    note?: string | undefined;
    /** For the control to be named by: the name gets `{uid}-l`, the note `{uid}-n`. */
    uid?: string | undefined;
    /** How wide the control is beside the name, in rem. Unset: as wide as it is. */
    control?: number | undefined;
    /** The control is small enough to stay beside the name at any width. */
    beside?: boolean;
    /** A picker with many parts: below the name at full width, at any size. */
    block?: boolean;
    /** The name is a heading: what is under it is more than one control. */
    heading?: boolean;
    /** A button when the whole row is what is pressed. */
    as?: 'div' | 'button';
    children?: Snippet;
  }
  let {
    label,
    note,
    uid,
    control,
    beside = false,
    block = false,
    heading = false,
    as = 'div',
    children,
    class: more,
    ...rest
  }: Props = $props();
  // Inside a button only what may stand in a line of text.
  const part = $derived(as === 'button' ? 'span' : 'div');
</script>

<svelte:element
  this={as}
  class={['setting', { beside, block }, more]}
  style:--does={control === undefined ? null : `${control}rem`}
  {...rest}
>
  <svelte:element this={part} class="words">
    <svelte:element this={heading ? 'h3' : 'span'} class="t-label" id={uid ? `${uid}-l` : undefined}>
      {label}
    </svelte:element>
    {#if note}<span class="t-small ink-2" id={uid ? `${uid}-n` : undefined}>{note}</span>{/if}
  </svelte:element>
  {#if children}<svelte:element this={part} class="does">{@render children()}</svelte:element>{/if}
</svelte:element>

<style>
  .setting {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8) var(--s24);
    width: 100%;
    min-height: 3.5rem;
    padding: var(--s12) 0;
    border-radius: var(--round);
    text-align: left;
  }
  button.setting:disabled {
    opacity: 0.45;
    cursor: default;
  }
  /* The name takes what is left, so the control keeps its width until there is no room and it takes a line of its own. */
  .words {
    display: grid;
    flex: 999 1 12rem;
    gap: var(--s4);
    min-width: 0;
  }
  .does {
    display: flex;
    flex: 1 0 var(--does, auto);
    gap: var(--s8);
    max-width: 100%;
  }
  .does > :global(*) {
    flex: 1 1 auto;
    min-width: 0;
  }
  .beside {
    flex-wrap: nowrap;
  }
  .beside > .words {
    flex: 1 1 0;
  }
  .beside > .does {
    flex: none;
  }
  /* On a phone what is chosen or nudged always stands below, however short the name is; a switch stays beside it. */
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .setting:not(.beside) > .does {
      flex-basis: 100%;
    }
  }
  /* Large text on a phone: a switch stays on the line of its name, and what it changes has the whole width under both. */
  @media (max-width: 18rem) {
    .beside {
      flex-wrap: wrap;
      column-gap: var(--s4);
    }
    .beside > .words {
      display: contents;
    }
    .beside > .words > .t-label {
      flex: 1 1 0;
      min-width: 0;
    }
    .beside > .words > .t-small {
      order: 1;
      flex-basis: 100%;
    }
  }
  .block > .does {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    flex-basis: 100%;
    gap: var(--s12);
    justify-items: stretch;
  }
</style>
