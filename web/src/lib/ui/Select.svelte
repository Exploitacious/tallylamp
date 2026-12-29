<script lang="ts" generics="V extends string | number">
  import Icon from './Icon.svelte';
  import { menu } from './menu.svelte';
  import { pressed } from './pressed';
  import Row from './Row.svelte';

  interface Option {
    value: V;
    label: string;
    note?: string;
  }
  interface Props {
    value: V;
    label: string;
    /** What the choice changes, where the name does not say it all. */
    note?: string | undefined;
    options: Option[];
    /** Say the label inside the button ("Sort: New") instead of above it. */
    inline?: boolean;
    /**
     * The button alone, where the name already stands beside it: a table of names with a choice for each. The label is still
     * what the button is called. A row of its own there would say the name twice and draw its line across half the table.
     */
    alone?: boolean;
    disabled?: boolean;
    onchange?: (value: V) => void;
    /** For a choice that writes to the server and can be refused. As with a switch, it answers once `value` is read again. */
    save?: (value: V) => Promise<boolean>;
  }
  let {
    value = $bindable(),
    label,
    note,
    options,
    inline = false,
    alone = false,
    disabled = false,
    onchange,
    save,
  }: Props = $props();
  let button = $state<HTMLElement>();
  const uid = $props.id();
  const send = pressed();
  let mine = $state<V>();
  const shown = $derived(mine ?? value);
  const now = $derived(options.find((o) => o.value === shown));
  async function choose(to: V) {
    if (to === shown) return; // chosen already: nothing changed, so nothing is written
    // Shown at once either way.
    if (save) mine = to;
    else value = to;
    onchange?.(to);
    if (save)
      await send(
        () => save(to),
        () => (mine = undefined),
      );
  }

  function open() {
    if (!button) return;
    menu.open(
      options.map((o) => ({
        label: o.label,
        note: o.note,
        checked: o.value === shown,
        run: () => void choose(o.value),
      })),
      { at: button, title: label, match: true },
    );
  }
</script>

{#snippet choice()}
  <button
    bind:this={button}
    type="button"
    class="value t-value"
    aria-haspopup="menu"
    aria-labelledby="{uid}-l {uid}-v"
    aria-describedby={note ? `${uid}-n` : undefined}
    {disabled}
    onclick={open}
    onkeydown={(e) => {
      if (e.key === 'ArrowDown' && !document.documentElement.hasAttribute('data-remote')) {
        e.preventDefault();
        open();
      }
    }}
  >
    <!-- In a row a long value takes a second line; inline it stays on one. -->
    <span class={{ cut: inline }}>
      {#if inline}<span class="ink-2">{label}</span>{/if}
      <span id="{uid}-v">{now?.label ?? 'Choose'}</span>
    </span>
    <Icon name="down" size={1} />
  </button>
{/snippet}

{#if inline || alone}
  <div class="select inline">
    <span id="{uid}-l" class="vh">{label}</span>
    {@render choice()}
  </div>
{:else}
  <Row {label} {note} {uid} control={15}>{@render choice()}</Row>
{/if}

<style>
  .inline {
    display: grid;
    min-width: 0;
  }
  .value {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s8);
    min-width: 0;
    min-height: var(--control);
    padding: var(--s4) 0.625rem var(--s4) var(--s12);
    text-align: left;
    overflow-wrap: anywhere;
    border-radius: var(--round);
    background: var(--glass-2);
  }
  .value:hover {
    background: var(--glass-3);
  }
  /* Large text on a phone: the choice is read whole, on two lines. */
  @media (max-width: 18rem) {
    .value > .cut {
      white-space: normal;
    }
  }
  .value > :global(svg) {
    color: var(--ink-2);
  }
  .value:disabled {
    opacity: 0.45;
    cursor: default;
  }
</style>
