<script lang="ts">
  import { untrack } from 'svelte';
  import { notices, type NoticeItem } from '../api/stores.svelte';
  import Icon from './Icon.svelte';
  import IconButton from './IconButton.svelte';

  /**
   * Past this the sentence and its button do not share a line, and the button goes under: beside it the words stood in a narrow
   * column, and on a small phone the close button was off the screen. A letter of the button counts four times: it never wraps.
   */
  const LONG = 90;
  let home = $state<HTMLElement>();
  let box = $state<HTMLElement>();
  let last = 0;
  /** What had focus before somebody moved to a button here. */
  let from: HTMLElement | null = null;

  /**
   * An open sheet makes everything outside it dead to a press, whatever lies on top, so Undo has to be inside the sheet. Notices
   * move into the one that is open and out of it again when it closes.
   */
  function place(again: boolean) {
    if (!box || !home) return;
    const sheets = document.querySelectorAll<HTMLElement>('dialog[open]');
    const at = sheets[sheets.length - 1] ?? home;
    if (box.parentElement !== at) {
      at.append(box); // this also closes it
      again = true;
    }
    if (!again || !box.showPopover) return;
    if (box.matches(':popover-open')) box.hidePopover();
    box.showPopover();
  }
  const some = $derived(notices.items.length > 0);
  $effect(() => {
    if (!some) return;
    const watch = new MutationObserver(() => place(false));
    watch.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['open'] });
    return () => watch.disconnect();
  });
  $effect(() => {
    const newest = notices.items[notices.items.length - 1]?.id ?? 0;
    untrack(() => {
      if (newest > last) place(true);
      last = Math.max(last, newest);
    });
  });

  /** Gone with the focus in it: back to where the person was. */
  const leaving = (el: HTMLElement) => () => {
    if (el.contains(document.activeElement) && from?.isConnected) from.focus({ preventScroll: true });
  };
  const act = (n: NoticeItem, el: Element) => {
    const back = el.closest('.notices')?.contains(document.activeElement) ? from : null;
    notices.close(n.id);
    if (back?.isConnected) back.focus({ preventScroll: true });
    n.action?.run();
  };
</script>

<div bind:this={home}>
  <div
    bind:this={box}
    class="notices"
    popover="manual"
    role="status"
    aria-live="polite"
    data-fixed
    data-dock
    onfocusin={(e) => {
      const was = e.relatedTarget as HTMLElement | null;
      if (was && !box?.contains(was)) from = was;
    }}
  >
    {#each notices.items as n (n.id)}
      <div
        class={['notice', n.kind, { long: n.action && n.say.length + 4 * n.action.label.length > LONG }]}
        data-over-picture
        role="group"
        onpointerenter={() => notices.hold(n.id)}
        onpointerleave={() => notices.release(n.id)}
        onfocusin={() => notices.hold(n.id)}
        onfocusout={() => notices.release(n.id)}
        {@attach (el) => leaving(el as HTMLElement)}
      >
        {#if n.kind !== 'info'}<span class="mark">
            <Icon name={n.kind === 'good' ? 'check' : 'warn'} size={1.25} />
          </span>{/if}
        <p class="t-label">{n.say}</p>
        {#if n.action}
          <button type="button" class="act t-label" data-offer onclick={(e) => act(n, e.currentTarget)}>
            {n.action.label}
          </button>
        {/if}
        <IconButton icon="close" label="Dismiss" size="s" onclick={() => notices.close(n.id)} />
      </div>
    {/each}
  </div>
</div>

<style>
  .notices {
    position: fixed;
    inset: auto auto calc(var(--s24) + var(--tabs) + var(--dock) + var(--foot) + var(--ask)) var(--gutter);
    z-index: 80;
    display: grid;
    gap: var(--s8);
    width: max-content;
    max-width: min(30rem, calc(100vw - 2 * var(--gutter)));
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink-1);
    overflow: visible;
    pointer-events: none;
  }
  .notice {
    display: flex;
    align-items: center;
    gap: var(--s12);
    padding: 0.375rem 0.375rem 0.375rem var(--s16);
    border-radius: 12px;
    background: var(--glass-3);
    box-shadow: var(--shadow);
    pointer-events: auto;
    animation: in var(--calm) var(--ease);
  }
  p {
    flex: 1;
    padding-block: 0.375rem;
  }
  .mark {
    color: var(--ink-2);
  }
  .warn .mark {
    color: var(--warn);
  }
  .act {
    flex: none;
    min-height: max(2rem, var(--hit));
    padding: 0 0.625rem;
    border-radius: 6px;
    font-weight: var(--t-button-wt);
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 0.25em;
  }
  .act:hover {
    background: var(--glass-4);
  }
  .long {
    display: grid;
    row-gap: 0;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas:
      'mark say shut'
      '. act act';
  }
  .long .mark {
    grid-area: mark;
  }
  .long p {
    grid-area: say;
  }
  .long .act {
    grid-area: act;
    justify-self: end;
  }
  .long > :global(:last-child) {
    grid-area: shut;
    align-self: start;
  }
  /* Large text on a phone: every notice stacks as a long one does, within the window, and a long word breaks. */
  @media (max-width: 18rem) {
    .notices {
      grid-template-columns: minmax(0, 1fr);
    }
    .notice {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto;
      grid-template-areas:
        'mark say shut'
        '. act act';
      gap: 0 var(--s8);
      padding-left: var(--s8);
    }
    /* A warning's mark shares the line of the close button, and the sentence has the whole width under them. */
    .notice:not(.info) {
      grid-template-areas:
        'mark . shut'
        'say say say'
        '. act act';
    }
    .mark {
      grid-area: mark;
      align-self: center;
    }
    p {
      grid-area: say;
      overflow-wrap: anywhere;
    }
    .act {
      grid-area: act;
      justify-self: end;
    }
    .notice > :global(:last-child) {
      grid-area: shut;
      align-self: start;
      max-width: max(44px, 13vw);
    }
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .notices {
      inset-inline: var(--s8);
      bottom: calc(var(--s8) + var(--tabs) + var(--dock) + var(--foot) + var(--ask));
      width: auto;
      max-width: none;
    }
  }
  /* Over the picture the lower left is where the name of the channel being surfed to stands: notices go under the titles. */
  :global(:root[data-picture]) .notices {
    inset: calc(5.25rem + env(safe-area-inset-top, 0px)) auto auto var(--gutter);
    width: max-content;
    max-width: min(30rem, calc(100vw - 2 * var(--gutter)));
  }
  @media (min-width: 1000px) {
    :global(:root[data-picture][data-strip]) .notices {
      left: calc(28rem + var(--gutter));
    }
  }
  /* Large text on a narrow phone: the buttons stand beside and under the sentence, never past the window. */
  @media (max-width: 19rem) {
    .notices {
      grid-template-columns: minmax(0, 1fr);
    }
    .notice {
      display: grid;
      gap: 0 var(--s4);
      padding-left: var(--s8);
      grid-template-columns: minmax(0, 1fr) auto;
      grid-template-areas:
        'say shut'
        'act act';
    }
    /* The sentence says what the mark would. */
    .mark {
      display: none;
    }
    p {
      grid-area: say;
      overflow-wrap: anywhere;
    }
    .act {
      grid-area: act;
      justify-self: end;
    }
    .notice > :global(:last-child) {
      grid-area: shut;
      align-self: start;
    }
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(0.5rem);
    }
  }
</style>
