<script lang="ts">
  import { clock } from '../lib/clock.svelte';
  import { dayName, daysBetween, shortDate } from '../lib/format/time';
  import { daysOf, midnight, primeTime, type Extent } from '../lib/guide/axis';
  import { setPrefs } from '../lib/api/acts';
  import { look } from '../lib/look.svelte';
  import { Button, Field, IconButton, KeyHint, menu } from '../lib/ui';

  interface Props {
    /** The half hour at the left edge. */
    edge: number;
    home: boolean;
    extent: Extent;
    filter: string;
    onfilter: (q: string) => void;
    /** Down or Enter in the field: to the channels. */
    onenter: () => void;
    onnow: () => void;
    ontime: (t: number) => void;
    onday: (by: number) => void;
    onpickday: (midnight: number) => void;
    /** Narrow: the day and the jumps matter more than the words. */
    tight?: boolean;
  }
  let {
    edge,
    home,
    extent,
    filter,
    onfilter,
    onenter,
    onnow,
    ontime,
    onday,
    onpickday,
    tight = false,
  }: Props = $props();

  let field = $state<HTMLInputElement>();
  export function focusFilter(more = ''): void {
    if (!field) return;
    field.focus();
    if (more) {
      onfilter(more);
      requestAnimationFrame(() => field?.setSelectionRange(99, 99));
    } else field.select();
  }

  const now = $derived(clock.minute);
  const shown = $derived(edge || now);
  const label = $derived(shortDate(shown));
  const evening = $derived(primeTime(now));
  const days = $derived(daysOf(extent));
  const first = $derived(midnight(shown) <= (days[0] ?? 0));
  const last = $derived(midnight(shown) >= (days[days.length - 1] ?? 0));

  function pick(e: MouseEvent) {
    menu.open(
      days.map((d) => ({
        label: Math.abs(daysBetween(now, d)) < 7 && daysBetween(now, d) >= -1 ? dayName(d, now) : shortDate(d),
        note: Math.abs(daysBetween(now, d)) < 7 && daysBetween(now, d) >= -1 ? shortDate(d) : undefined,
        checked: midnight(shown) === d,
        run: () => onpickday(d),
      })),
      { at: e.currentTarget as Element, title: 'Day' },
    );
  }
</script>

<div class={['strip', { tight }]} data-nav="row">
  <div class="day">
    <IconButton
      icon="left"
      label="Previous day"
      hint="Shift+ArrowLeft"
      size="s"
      disabled={first}
      onclick={() => onday(-1)}
    />
    <Button kind="quiet" size="s" onclick={pick} aria-label="Day: {label}. Choose another day">
      <span class="date num">{label}</span>
    </Button>
    <IconButton
      icon="right"
      label="Next day"
      hint="Shift+ArrowRight"
      size="s"
      disabled={last}
      onclick={() => onday(1)}
    />
  </div>
  <Button size="s" pressed={home} onclick={onnow}>Now</Button>
  <Button size="s" onclick={() => ontime(evening.at)}>{evening.tomorrow ? 'Tomorrow night' : 'Tonight'}</Button>
  <span class="gap"></span>
  <div class="find">
    <Field
      bind:el={field}
      bind:value={() => filter, onfilter}
      label="Filter channels"
      quiet
      icon="filter"
      placeholder="Filter channels"
      clear
      enterkeyhint="done"
      onkeydown={(e) => {
        if (e.key === 'Escape' && filter) {
          e.preventDefault();
          e.stopPropagation();
          onfilter('');
        } else if (e.key === 'Enter' || e.key === 'ArrowDown' || e.key === 'Escape') {
          e.preventDefault();
          e.stopPropagation();
          onenter();
        }
      }}
    >
      {#snippet trailing()}{#if !filter && !look.touch}<span class="key"><KeyHint keys="f" /></span>{/if}{/snippet}
    </Field>
  </div>
  {#if !tight}<IconButton
      icon="density"
      label={look.density === 'compact' ? 'Taller rows' : 'More rows'}
      pressed={look.density !== 'compact'}
      onclick={() => setPrefs({ density: look.density === 'compact' ? 'comfortable' : 'compact' })}
    />{/if}
</div>

<style>
  .strip {
    display: flex;
    align-items: center;
    gap: var(--s8);
    min-width: 0;
    height: 3.25rem;
    padding-right: var(--gutter);
  }
  .day {
    display: flex;
    align-items: center;
    margin-right: var(--s8);
  }
  .date {
    display: inline-block;
    min-width: 5rem;
    color: var(--ink-1);
    text-align: center;
  }
  .gap {
    flex: 1;
  }
  .find {
    flex: 0 1 15rem;
    min-width: 7rem;
  }
  .find > :global(.field) {
    grid-template-columns: minmax(0, 1fr);
  }
  .key {
    padding-right: var(--s8);
  }
  .tight {
    padding-inline: var(--gutter);
  }
  .tight .find {
    flex: 0 1 11.75rem; /* its hint in full, at any text size */
  }
  .date {
    white-space: nowrap;
  }
  /* Large text in a narrow window: the filter takes a line of its own. */
  @media (max-width: 39rem) {
    .tight {
      flex-wrap: wrap;
      height: auto;
      min-height: 3.25rem;
    }
    .tight .find {
      flex: 1 1 11rem;
    }
  }
</style>
