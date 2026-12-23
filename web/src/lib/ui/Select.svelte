<script lang="ts" generics="V extends string | number">
  import Icon from './Icon.svelte';
  import { menu } from './menu.svelte';

  interface Option {
    value: V;
    label: string;
    note?: string;
  }
  interface Props {
    value: V;
    label: string;
    options: Option[];
    /** Say the label inside the button ("Sort: New") instead of above it. */
    inline?: boolean;
    disabled?: boolean;
    onchange?: (value: V) => void;
  }
  let { value = $bindable(), label, options, inline = false, disabled = false, onchange }: Props = $props();
  let button = $state<HTMLElement>();
  const uid = $props.id();
  const now = $derived(options.find((o) => o.value === value));

  function open() {
    if (!button) return;
    menu.open(
      options.map((o) => ({
        label: o.label,
        note: o.note,
        checked: o.value === value,
        run: () => {
          value = o.value;
          onchange?.(o.value);
        },
      })),
      { at: button, title: label, match: true },
    );
  }
</script>

<div class={['select', { inline }]}>
  <span id="{uid}-l" class={['t-label', { vh: inline }]}>{label}</span>
  <button
    bind:this={button}
    type="button"
    class="t-label"
    aria-haspopup="menu"
    aria-labelledby="{uid}-l {uid}-v"
    {disabled}
    onclick={open}
    onkeydown={(e) => {
      if (e.key === 'ArrowDown' && !document.documentElement.hasAttribute('data-tv')) {
        e.preventDefault();
        open();
      }
    }}
  >
    <span class="cut">
      {#if inline}<span class="ink-2">{label}</span>{/if}
      <span id="{uid}-v">{now?.label ?? 'Choose'}</span>
    </span>
    <Icon name="down" size={1} />
  </button>
</div>

<style>
  .select {
    display: grid;
    gap: 0.375rem;
    min-width: 0;
  }
  button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s8);
    min-height: var(--control);
    padding: 0 0.625rem 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  button:hover {
    background: var(--glass-3);
  }
  button > :global(svg) {
    color: var(--ink-2);
  }
  button:disabled {
    opacity: 0.45;
    cursor: default;
  }
</style>
