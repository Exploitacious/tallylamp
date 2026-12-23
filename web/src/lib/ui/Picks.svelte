<script lang="ts">
  import Button from './Button.svelte';
  import Chips from './Chips.svelte';
  import Field from './Field.svelte';

  /** Some out of many: languages, countries. What is chosen comes first, the common ones next, and the rest behind a button. */
  interface Option {
    id: string;
    name: string;
    count?: number | undefined;
  }
  interface Props {
    label: string;
    options: Option[];
    value: string[];
    /** How many are shown before More. */
    few?: number;
    /** The last one cannot be taken away. */
    least?: number;
    onchange: (value: string[]) => void;
  }
  let { label, options, value, few = 10, least = 0, onchange }: Props = $props();
  let all = $state(false);
  let q = $state('');
  // The order is settled when the options arrive: chips do not trade places when one is pressed.
  let first = $state.raw<string[]>([]);
  $effect.pre(() => {
    void options;
    first = [...value];
  });
  const order = $derived([
    ...first.map((id) => options.find((o) => o.id === id) ?? { id, name: id }),
    ...options.filter((o) => !first.includes(o.id)),
  ]);
  const words = $derived(q.trim().toLowerCase());
  const shown = $derived(
    words ? order.filter((o) => o.name.toLowerCase().includes(words)) : all ? order : order.slice(0, few),
  );
  function flip(id: string) {
    if (!value.includes(id)) onchange([...value, id]);
    else if (value.length > least) onchange(value.filter((v) => v !== id));
  }
</script>

<div class="picks">
  {#if all && order.length > 24}
    <Field bind:value={q} label="Find in {label.toLowerCase()}" quiet icon="search" placeholder="Find" clear />
  {/if}
  <Chips
    {label}
    wrap
    {value}
    chips={shown.map((o) => ({ value: o.id, label: o.name, count: o.count }))}
    onchange={flip}
  />
  {#if !all && order.length > few}
    <Button kind="quiet" size="s" icon="plus" onclick={() => (all = true)}>{order.length - few} more</Button>
  {/if}
</div>

<style>
  .picks {
    display: grid;
    justify-items: start;
    gap: var(--s8);
  }
  .picks > :global(.quiet) {
    margin-left: calc(-1 * var(--s8));
  }
</style>
