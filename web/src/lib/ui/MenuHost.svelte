<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { notices } from '../api';
  import { count } from '../format/words';
  import { look } from '../look.svelte';
  import { noticesClear } from './clear';
  import Icon from './Icon.svelte';
  import KeyHint from './KeyHint.svelte';
  import { menu, type MenuItem } from './menu.svelte';

  let box = $state<HTMLDialogElement>();
  let place = $state({ x: 0, y: 0, from: 'top left' });
  const open = $derived(menu.now);
  const sheet = $derived(look.frame === 'phone');
  const ticks = $derived(!!open?.items.some((i) => i?.checked !== undefined));

  $effect(() => {
    if (!open || !box) return;
    const el = box;
    if (!el.open) el.showModal();
    if (!sheet) {
      const r = open.at;
      const w = el.offsetWidth;
      const h = el.offsetHeight;
      const gap = open.point ? 2 : 6;
      const right = r.left + w > innerWidth - 8;
      const up = r.bottom + gap + h > innerHeight - 8 && r.top - gap - h > 0;
      place = {
        x: Math.max(8, right ? r.right - w : r.left),
        y: up ? r.top - gap - h : Math.max(8, Math.min(r.bottom + gap, innerHeight - h - 8)),
        from: `${up ? 'bottom' : 'top'} ${right ? 'right' : 'left'}`,
      };
    }
    void tick().then(() => {
      const to =
        el.querySelector<HTMLElement>('[aria-checked=true]') ??
        el.querySelector<HTMLElement>('button[role^=menuitem], [data-item]');
      // With a finger, or with nothing to press, the menu itself has the focus, so that its keys still arrive.
      if ((look.touch && !look.remote) || !to) el.querySelector<HTMLElement>('[role=menu]')?.focus();
      else to.focus();
    });
  });

  $effect(() => {
    for (const item of menu.now?.items ?? []) {
      const why = item?.moved?.();
      if (why) return untrack(() => void (menu.close(), notices.say(why)));
    }
  });

  /**
   * The focus is back where the menu was opened from before what was chosen runs: a sheet notes where it stood, to put it
   * there again when it closes, and an item of a menu that is going is no such place.
   */
  function choose(item: MenuItem) {
    const back = menu.now?.back;
    box?.close(); // what is under an open one cannot take the focus
    back?.focus({ preventScroll: true });
    menu.choose(item);
  }
  /** A letter jumps to the item that starts with it. */
  function typed(e: KeyboardEvent) {
    if (e.key === 'Tab') {
      e.preventDefault();
      menu.close();
      return;
    }
    if (e.key.length !== 1 || e.ctrlKey || e.metaKey || !box) return;
    const items = [...box.querySelectorAll<HTMLElement>('[role^=menuitem]')];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const hit = [...items.slice(at + 1), ...items.slice(0, at + 1)].find((i) =>
      i.textContent?.trim().toLowerCase().startsWith(e.key.toLowerCase()),
    );
    if (hit) {
      e.preventDefault();
      hit.focus();
    }
  }
  const role = (i: MenuItem) => (i.checked === undefined ? 'menuitem' : 'menuitemradio');
</script>

{#snippet inside(item: MenuItem)}
  {#if ticks}
    <span class="tick">
      {#if item.checked}<Icon name="check" size={1.125} />{/if}
    </span>
  {:else if item.icon}
    <Icon name={item.icon} size={1.25} />
  {/if}
  <span class="words">
    <span>{item.label}</span>{#if item.note}<span class="t-small ink-2">{item.note}</span>{/if}
  </span>
  {#if item.hint && !sheet && !look.tv}<KeyHint keys={item.hint} />{/if}
  {#if item.count !== undefined}<span class="t-small num ink-2">{count(item.count)}</span>{/if}
{/snippet}

{#if open}
  <dialog
    bind:this={box}
    {@attach noticesClear}
    class={['menu', { sheet }]}
    data-layer
    data-over-picture
    aria-label={open.title || 'More'}
    style:transform-origin={sheet ? null : place.from}
    style:left={sheet ? null : `${place.x}px`}
    style:top={sheet ? null : `${place.y}px`}
    style:min-width={open.match && !sheet ? `${open.at.width}px` : null}
    oncancel={(e) => {
      e.preventDefault();
      menu.close();
    }}
    onclick={(e) => e.target === box && menu.close()}
    onkeydown={typed}
    oncontextmenu={(e) => e.preventDefault()}
  >
    <div class="in" role="menu" tabindex="-1" data-nav="list">
      {#if open.title && (sheet || look.tv)}<p class="title t-head cut-2">{open.title}</p>{/if}
      {#each open.items as item, i (i)}
        {#if item?.run}
          <button
            type="button"
            class="item t-label"
            role={role(item)}
            aria-checked={item.checked}
            disabled={item.disabled}
            onclick={() => choose(item)}
            onpointermove={(e) => e.pointerType === 'mouse' && e.currentTarget.focus({ preventScroll: true })}
          >
            {@render inside(item)}
          </button>
        {:else if item}
          <!-- Nothing to press. A remote still has to stand on it, or a long list could not be read to its end. -->
          <div
            class="item t-label"
            role="menuitem"
            aria-disabled="true"
            tabindex={look.remote ? -1 : undefined}
            data-item={look.remote ? '' : undefined}
          >
            {@render inside(item)}
          </div>
        {:else}
          <hr />
        {/if}
      {/each}
    </div>
  </dialog>
{/if}

<style>
  .menu {
    position: fixed;
    margin: 0;
    padding: 0.3125rem;
    border: 0;
    min-width: 13rem;
    max-width: min(24rem, calc(100vw - 16px));
    max-height: calc(100vh - 16px);
    overflow: auto;
    overscroll-behavior: contain;
    border-radius: 10px;
    background: var(--glass-1);
    color: var(--ink-1);
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
    animation: pop var(--quick) var(--ease);
  }
  .menu::backdrop {
    background: none;
  }
  .in {
    display: grid;
    /* No wider than the menu, whatever stands in it: large text made the list wider, and it went sideways. */
    grid-template-columns: minmax(0, 1fr);
    overflow-wrap: anywhere;
    outline: none;
  }
  .item {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: max(2.25rem, var(--hit));
    padding: 0.3125rem 0.625rem;
    border-radius: 6px;
    color: var(--ink-1);
    outline: none;
  }
  .item > :global(svg) {
    color: var(--ink-2);
  }
  .item:focus {
    background: var(--glass-3);
  }
  .item:disabled {
    color: var(--ink-3);
    cursor: default;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .tick {
    width: 1.125rem;
  }
  hr {
    height: 1px;
    margin: 0.3125rem 0.625rem;
    border: 0;
    background: var(--line-1);
  }
  /* Room above and below as a margin: a clamp shows the next line in its own padding. */
  .title {
    margin-block: 0.5rem 0.625rem;
    padding-inline: 0.625rem;
  }
  /* Large text on a phone: the name is read whole, and the menu under it scrolls. */
  @media (max-width: 18rem) {
    .title {
      -webkit-line-clamp: none;
      line-clamp: none;
    }
  }

  :global([data-density='comfortable']) .item {
    min-height: 2.75rem;
  }

  .sheet {
    inset: auto 0 0;
    width: 100%;
    min-width: 0; /* large text made the menu's own least width more than the window */
    max-width: none;
    max-height: 80vh;
    padding: var(--s8) var(--s8) calc(var(--s12) + env(safe-area-inset-bottom, 0px));
    border-radius: var(--sheet) var(--sheet) 0 0;
    animation-name: rise;
    animation-duration: var(--calm);
  }
  .sheet::backdrop {
    background: var(--veil);
    animation: fade var(--calm) linear;
  }
  .sheet .item {
    min-height: 3rem;
    gap: var(--s16);
    padding-inline: var(--s12);
  }
  .sheet .title {
    padding-inline: var(--s12);
  }
  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.96);
    }
  }
  @keyframes rise {
    from {
      transform: translateY(100%);
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .menu {
      animation-name: fade;
    }
  }
</style>
