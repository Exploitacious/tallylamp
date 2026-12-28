<script lang="ts">
  import { tick } from 'svelte';
  import type { SvelteSet } from 'svelte/reactivity';
  import { cardMenu } from '../../lib/menus';
  import { type Card } from '../../lib/api';
  import { focus, navHost, type Dir } from '../../lib/focus';
  import { look } from '../../lib/look.svelte';
  import { Icon, IconButton, menu, rem, RowCard, tip, type MenuItems } from '../../lib/ui';
  import { between, moveTo } from './order';

  /**
   * Channels in the order a person wants. Dragged by the handle, or picked up with Enter on it and carried with the arrows; Alt with
   * an arrow moves a row without picking it up. While rows are being chosen a press chooses.
   */
  interface Props {
    cards: Card[];
    label: string;
    onorder: (keys: string[]) => void;
    /** Above the usual menu of a channel. */
    menuFor: (card: Card) => MenuItems;
    choosing: boolean;
    chosen: SvelteSet<string>;
  }
  let { cards, label, onorder, menuFor, choosing = $bindable(), chosen }: Props = $props();

  /** Of a row, in rem. Read from across the room its three lines are larger beside the rem (tokens.css). */
  let width = $state(0);
  /** Large text on a phone, where a long name takes a third line. */
  const narrow = matchMedia('(max-width: 18rem)');
  /** Rows are one height, so that dragging can count them: taller where a long name takes two lines or three (RowCard). */
  const height = $derived(look.tv ? 5 : width >= 700 ? 4.25 : rem() && narrow.matches ? 6.5 : 5.75);
  let list = $state<HTMLElement>();
  let said = $state('');

  // ---- carried with the keys ----

  let held = $state<string>();
  /** The order while something is carried; the real one follows when it is put down. */
  let trial = $state.raw<string[]>();
  const keys = $derived(trial ?? cards.map((c) => c.key));
  const rows = $derived.by(() => {
    const by = new Map(cards.map((c) => [c.key, c]));
    return keys.flatMap((k) => by.get(k) ?? []);
  });
  const nameOf = (key: string) => cards.find((c) => c.key === key)?.title ?? '';

  async function step(key: string, by: number) {
    const at = keys.indexOf(key);
    const to = at + by;
    if (at < 0 || to < 0 || to >= keys.length) return;
    trial = moveTo(keys, at, to);
    said = `${nameOf(key)}, ${to + 1} of ${keys.length}`;
    const from = document.activeElement?.hasAttribute('data-handle') ? '[data-handle]' : 'a[data-item]';
    await tick(); // moving a row takes the focus out of it
    const el = list?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"] ${from}`);
    if (el) focus(el);
  }
  function lift(key: string) {
    if (held === key) return drop(true);
    held = key;
    trial = [...keys];
    said = `${nameOf(key)} is picked up. Arrows move it, Enter puts it down, Escape puts it back.`;
  }
  function drop(keep: boolean) {
    const order = trial;
    const name = held ? nameOf(held) : '';
    held = undefined;
    trial = undefined;
    if (keep && order) onorder(order);
    said = keep ? `${name} is put down.` : `${name} is back where it was.`;
  }
  const host = {
    move(dir: Dir) {
      if (!held) return false;
      if (dir === 'up' || dir === 'down') void step(held, dir === 'up' ? -1 : 1);
      return true;
    },
  };
  function keyed(e: KeyboardEvent) {
    const key = (e.target as HTMLElement).closest<HTMLElement>('[data-key]')?.dataset.key;
    if (!key) return;
    if (held && (e.key === 'Escape' || e.key === 'GoBack' || e.key === 'BrowserBack')) {
      e.preventDefault();
      e.stopPropagation();
      drop(false);
    } else if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault();
      void step(key, e.key === 'ArrowUp' ? -1 : 1).then(() => !held && settle());
    }
  }
  /** A run of quick moves is one change. */
  let soon: ReturnType<typeof setTimeout> | undefined;
  function settle() {
    clearTimeout(soon);
    soon = setTimeout(() => !held && trial && drop(true), 600);
  }
  $effect(() => () => {
    clearTimeout(soon);
    if (!held && trial) onorder(trial);
  });

  // ---- dragged ----

  let drag = $state.raw<{ key: string; from: number; to: number; by: number }>();
  let start = 0;
  let pointer = 0;
  let frame = 0;
  function grab(e: PointerEvent, key: string) {
    if (e.button !== 0) return;
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    start = e.clientY + scrollY;
    pointer = e.clientY;
    const from = keys.indexOf(key);
    drag = { key, from, to: from, by: 0 };
    frame = requestAnimationFrame(edge);
  }
  function follow() {
    if (!drag) return;
    const by = pointer + scrollY - start;
    const to = Math.max(0, Math.min(keys.length - 1, drag.from + Math.round(by / (height * rem()))));
    drag = { ...drag, by, to };
  }
  /** Near the top or the bottom of the window the page comes along. */
  function edge() {
    if (!drag) return;
    const top = 110 - pointer;
    const bottom = pointer - (innerHeight - (look.frame === 'phone' ? 150 : 90));
    const by = top > 0 ? -Math.min(14, top / 6) : bottom > 0 ? Math.min(14, bottom / 6) : 0;
    if (by) {
      scrollBy(0, by);
      follow();
    }
    frame = requestAnimationFrame(edge);
  }
  function release(keep: boolean) {
    cancelAnimationFrame(frame);
    const d = drag;
    drag = undefined;
    if (d && keep && d.to !== d.from) onorder(moveTo(keys, d.from, d.to));
  }
  function shift(key: string, i: number): string | null {
    if (!drag) return null;
    if (key === drag.key) return `translateY(${drag.by}px)`;
    const step = height * rem();
    if (i > drag.from && i <= drag.to) return `translateY(${-step}px)`;
    if (i < drag.from && i >= drag.to) return `translateY(${step}px)`;
    return 'translateY(0)';
  }

  // ---- chosen ----

  let last: string | undefined;
  function choose(e: MouseEvent, key: string) {
    if (!choosing) return;
    e.preventDefault();
    e.stopPropagation();
    const on = !chosen.has(key);
    for (const k of e.shiftKey && last ? between(keys, last, key) : [key])
      if (on) chosen.add(k);
      else chosen.delete(k);
    last = key;
  }
  const items = (c: Card): MenuItems => [...menuFor(c), null, ...cardMenu(c)];
</script>

<svelte:window bind:innerWidth={width} />
<p class="vh" role="status">{said}</p>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<ul
  bind:this={list}
  class={{ moving: drag, choosing }}
  aria-label={label}
  data-nav="grid"
  data-enter="last"
  onkeydown={keyed}
  {@attach navHost(host)}
>
  {#each rows as card, i (card.key)}
    <li
      data-key={card.key}
      class={{ lifted: drag?.key === card.key || held === card.key, chosen: choosing && chosen.has(card.key) }}
      style:height="{height}rem"
      style:transform={shift(card.key, i)}
      onclickcapture={(e) => choose(e, card.key)}
    >
      {#if choosing}
        <span
          class={['box', { on: chosen.has(card.key) }]}
          role="checkbox"
          tabindex="-1"
          aria-checked={chosen.has(card.key)}
          aria-label="Choose {card.title}"
        >
          {#if chosen.has(card.key)}<Icon name="check" size={1} />{/if}
        </span>
      {:else}
        <button
          type="button"
          class="handle"
          data-handle
          data-item
          tabindex="-1"
          aria-label="Move {card.title}"
          aria-pressed={held === card.key}
          onclick={(e) => e.detail === 0 && lift(card.key)}
          onpointerdown={(e) => grab(e, card.key)}
          onpointermove={(e) => {
            pointer = e.clientY;
            follow();
          }}
          onpointerup={() => release(true)}
          onpointercancel={() => release(false)}
          onblur={() =>
            held === card.key &&
            trial &&
            document.hasFocus() &&
            setTimeout(() => {
              // Focus went elsewhere on purpose, not because the row was moved.
              if (held === card.key && !document.activeElement?.closest(`[data-key="${CSS.escape(card.key)}"]`))
                drop(true);
            }, 80)}
          {@attach tip(() => 'Drag, or Enter and the arrows')}
        >
          <Icon name="grip" size={1.25} />
        </button>
      {/if}
      <div class="card">
        <RowCard {card} star={false} menu={() => items(card)}>
          {#snippet trailing()}
            {#if !choosing && !look.tv}
              <span class={['tools', { touch: look.touch }]}>
                {#if !look.touch}<IconButton
                    icon="toTop"
                    label="Move to the top"
                    size="s"
                    tabindex={-1}
                    disabled={i === 0}
                    onclick={() => onorder(moveTo(keys, i, 0))}
                  />{/if}
                <IconButton
                  icon="more"
                  label="More for {card.title}"
                  size="s"
                  tabindex={-1}
                  onclick={(e) => menu.open(items(card), { at: e.currentTarget, title: card.title })}
                />
              </span>
            {/if}
          {/snippet}
        </RowCard>
      </div>
    </li>
  {/each}
</ul>

<style>
  ul {
    position: relative;
    max-width: 52rem;
    margin-left: calc(-1 * var(--s8));
    container-type: inline-size;
  }
  li {
    position: relative;
    display: flex;
    align-items: center;
    border-radius: var(--round);
  }
  .moving li {
    transition: transform var(--calm) var(--ease);
    user-select: none;
  }
  .moving .lifted {
    transition: none;
  }
  .lifted {
    z-index: 2;
    background: var(--glass-3);
    box-shadow: var(--shadow);
  }
  .chosen {
    background: var(--glass-2);
  }
  .card {
    flex: 1;
    min-width: 0;
  }
  @media (max-width: 699px) {
    /* What is on keeps to one line: the row has two for the name. */
    .card :global(.words > .t-small) {
      -webkit-line-clamp: 1;
      line-clamp: 1;
    }
  }
  @media (max-width: 359px) {
    .card :global(.nr) {
      display: none;
    }
    /* A narrow window with a pointer has two buttons on a row: above each other, the name keeps its width. */
    .card :global(.tools:not(.touch)) {
      flex-direction: column;
    }
  }
  /* Large text: the number goes and the buttons stop growing, so that the name has the row. */
  @media (max-width: 18rem) {
    .card :global(.nr) {
      display: none;
    }
    li > .box {
      margin-inline: 0.125rem;
    }
    .card :global(.row) {
      gap: 0;
      padding-right: 0;
    }
    /* What is on, on its one line: a clamp would end it after its first word where the second does not fit. */
    .card :global(.words > .t-small) {
      display: block;
      white-space: nowrap;
    }
    .handle,
    .card :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
  /* Larger still, the handle goes too: the row's menu moves a channel as well. */
  @media (max-width: 16rem) {
    li > .handle {
      display: none;
    }
  }
  /* And where large text has made the column narrow in a wider window: what the row's menu has gives way to the name. */
  @media (min-width: 700px) {
    @container (max-width: 30rem) {
      .card :global(.nr),
      .card :global(.tools > :first-child:not(:only-child)) {
        display: none;
      }
    }
  }
  .handle {
    display: grid;
    place-items: center;
    flex: none;
    width: 2.25rem;
    height: 3rem;
    border-radius: var(--round);
    color: var(--ink-3);
    cursor: grab;
    touch-action: none;
  }
  .handle[aria-pressed='true'] {
    color: var(--ink-1);
  }
  .moving .handle {
    cursor: grabbing;
  }
  .choosing li {
    cursor: pointer;
  }
  .box {
    display: grid;
    place-items: center;
    flex: none;
    width: 1.375rem;
    height: 1.375rem;
    margin: 0 0.4375rem;
    border-radius: 6px;
    box-shadow: inset 0 0 0 1.5px var(--ink-3);
  }
  .box.on {
    background: var(--ink-1);
    color: var(--on-ink);
    box-shadow: none;
  }
  .tools {
    display: flex;
    opacity: 0;
  }
  .touch,
  .tools:focus-within {
    opacity: 1;
  }
  @media (hover: hover) {
    li:hover .tools {
      opacity: 1;
    }
    .handle:hover {
      color: var(--ink-1);
    }
  }
</style>
