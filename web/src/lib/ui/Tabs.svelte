<script lang="ts" generics="V extends string">
  import { count } from '../format/words';
  import { edges } from './edges';

  interface Tab {
    value: V;
    label: string;
    count?: number | undefined;
    /** Makes it a link: the tab is part of the address. */
    href?: string | undefined;
  }
  interface Props {
    label: string;
    tabs: Tab[];
    value: V;
    onchange?: (value: V) => void;
  }
  let { label, tabs, value, onchange }: Props = $props();
  /** The chosen one is in sight from the start and after a choice, without moving the page. */
  const center = (row: HTMLElement) => {
    void value;
    const el = row.querySelector<HTMLElement>('[aria-current],[aria-selected=true]');
    if (el && row.scrollWidth > row.clientWidth)
      row.scrollLeft = el.offsetLeft - (row.clientWidth - el.offsetWidth) / 2;
  };
</script>

{#snippet words(t: Tab)}
  {t.label}{#if t.count !== undefined}<span class="n t-small num">{count(t.count)}</span>{/if}
{/snippet}

<div
  class="tabs"
  role={tabs[0]?.href ? 'navigation' : 'tablist'}
  aria-label={label}
  data-nav="row"
  data-enter="current"
  {@attach center}
  {@attach edges}
>
  {#each tabs as t (t.value)}
    {#if t.href}
      <a class="tab t-label" href={t.href} aria-current={t.value === value ? 'page' : undefined}>{@render words(t)}</a>
    {:else}
      <button
        type="button"
        class="tab t-label"
        role="tab"
        aria-selected={t.value === value}
        onclick={() => onchange?.(t.value)}
      >
        {@render words(t)}
      </button>
    {/if}
  {/each}
</div>

<style>
  .tabs {
    position: relative;
    display: flex;
    gap: var(--s24);
    margin-inline: calc(-1 * var(--gutter));
    padding-inline: var(--gutter);
    /* What the arrows bring into sight stands off the window's edge, ring and all. */
    scroll-padding-inline: var(--gutter);
    box-shadow: inset 0 -1px var(--line-1);
    overflow-x: auto;
    scrollbar-width: none;
  }
  .tab {
    position: relative;
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 0.4375rem;
    min-height: calc(var(--control) + 0.25rem);
    color: var(--ink-2);
    white-space: nowrap;
  }
  .tab::after {
    content: '';
    position: absolute;
    inset: auto 0 0;
    height: 0.1875rem;
    background: var(--ink-1);
    opacity: 0;
    transition: opacity var(--quick) var(--ease);
  }
  .tab:hover,
  .tab[aria-selected='true'],
  .tab[aria-current] {
    color: var(--ink-1);
  }
  .tab[aria-selected='true']::after,
  .tab[aria-current]::after {
    opacity: 1;
  }
  .tab:focus-visible {
    outline-offset: -0.1875rem;
    border-radius: var(--cell);
  }
  .n {
    color: var(--ink-3);
  }
</style>
