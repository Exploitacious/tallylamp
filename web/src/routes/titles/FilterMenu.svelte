<script lang="ts" module>
  export interface FilterOption {
    value: string;
    label: string;
    count?: number | undefined;
  }
</script>

<script lang="ts">
  import { Icon, menu } from '../../lib/ui';

  /** One filter: says its name while it is open to everything, and what was chosen once something was. */
  interface Props {
    name: string;
    /** The choice that takes the filter off. */
    any: string;
    value: string | undefined;
    label?: string | undefined;
    options: FilterOption[];
    onchange: (value: string | undefined) => void;
  }
  let { name, any, value, label, options, onchange }: Props = $props();
  let button = $state<HTMLElement>();

  function open() {
    if (!button) return;
    menu.open(
      [
        { label: any, checked: value === undefined, run: () => onchange(undefined) },
        ...options.map((o) => ({
          label: o.label,
          count: o.count,
          checked: o.value === value,
          run: () => onchange(o.value),
        })),
      ],
      { at: button, title: name, match: true },
    );
  }
</script>

<button
  bind:this={button}
  type="button"
  class={['t-label', { on: value !== undefined }]}
  aria-haspopup="menu"
  aria-label={value === undefined ? name : `${name}: ${label}`}
  onclick={open}
>
  <span class="cut">{value === undefined ? name : label}</span>
  <Icon name="down" size={1} />
</button>

<style>
  button {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    max-width: 13rem;
    min-height: calc(var(--control) - 0.25rem);
    padding: 0 0.625rem 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  button > :global(svg) {
    color: var(--ink-2);
  }
  .on {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .on > :global(svg) {
    color: inherit;
  }
  @media (hover: hover) {
    button:not(.on):hover {
      background: var(--glass-3);
    }
  }
</style>
