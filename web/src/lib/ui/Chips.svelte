<script lang="ts" generics="V extends string">
  import type { model } from '../api';
  import { count } from '../format/words';
  import { edges } from './edges';
  import Icon from './Icon.svelte';
  import type { IconName } from './icons';

  interface Chip {
    value: V;
    label: string;
    count?: number | undefined;
    hue?: model.Hue | undefined;
    icon?: IconName | undefined;
    /** Makes it a link: it leads somewhere instead of choosing something here. */
    href?: string | undefined;
  }
  interface Props {
    /** What they choose between, for a screen reader. */
    label: string;
    chips: Chip[];
    /** The chosen one, or the chosen ones when it is a list. */
    value: V | V[] | undefined;
    onchange?: (value: V) => void;
    /** Break onto more lines instead of scrolling sideways. */
    wrap?: boolean;
  }
  let { label, chips, value, onchange, wrap = false }: Props = $props();
  const many = $derived(Array.isArray(value));
  /** The chosen one is in sight from the start, without moving the page. */
  const center = (row: Element) => {
    const el = row.querySelector<HTMLElement>('.on');
    if (el && !wrap && row.scrollWidth > row.clientWidth)
      row.scrollLeft = el.offsetLeft - (row.clientWidth - el.offsetWidth) / 2;
  };
  const on = (v: V) => (Array.isArray(value) ? value.includes(v) : value === v);
</script>

{#snippet words(c: Chip)}
  {#if c.hue && c.hue !== 'general'}<span class="bar"></span>{/if}
  {#if c.icon}<Icon name={c.icon} size={1.125} />{/if}
  {c.label}
  {#if c.count !== undefined}<span class="n t-small num">{count(c.count)}</span>{/if}
{/snippet}

<div
  class={['chips', { wrap }]}
  role={chips[0]?.href ? 'navigation' : many ? 'group' : 'radiogroup'}
  aria-label={label}
  data-nav={wrap ? 'grid' : 'row'}
  data-enter="last"
  {@attach center}
  {@attach edges}
>
  {#each chips as c (c.value)}
    {#if c.href}
      <a class={['chip t-label', { on: on(c.value) }]} href={c.href} data-hue={c.hue}>{@render words(c)}</a>
    {:else}<button
        type="button"
        class={['chip t-label', { on: on(c.value) }]}
        data-hue={c.hue}
        role={many ? undefined : 'radio'}
        aria-checked={many ? undefined : on(c.value)}
        aria-pressed={many ? on(c.value) : undefined}
        onclick={(e) => {
          onchange?.(c.value);
          if (!wrap) e.currentTarget.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' });
        }}
      >
        {@render words(c)}
      </button>{/if}
  {/each}
</div>

<style>
  .chips {
    display: flex;
    position: relative;
    gap: 0.375rem;
    margin-inline: calc(-1 * var(--gutter));
    padding: 0.25rem var(--gutter);
    overflow-x: auto;
    scroll-padding-inline: var(--gutter);
    scrollbar-width: none;
    overscroll-behavior-x: contain;
  }
  :global([data-tv]) .chips:not(.wrap) {
    margin-block: -0.25rem;
    padding-block: 0.5rem;
  }
  .wrap {
    flex-wrap: wrap;
    margin: 0;
    padding: 0;
    overflow: visible;
  }
  .wrap .chip {
    max-width: 100%;
    white-space: normal;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 0.4375rem;
    min-height: max(calc(var(--control) - 0.375rem), var(--hit));
    padding: 0 0.75rem;
    border-radius: var(--round);
    background: var(--glass-2);
    white-space: nowrap;
  }
  .bar {
    width: 0.3125rem;
    height: 0.875rem;
    border-radius: 1px;
    background: var(--mark);
  }
  .n {
    color: var(--ink-2);
  }
  .on {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .on .n {
    color: inherit;
    opacity: 0.7;
  }
  @media (hover: hover) {
    .chip:not(.on):hover {
      background: var(--glass-3);
    }
  }
</style>
