<script lang="ts">
  import { pressed } from './pressed';
  import Row from './Row.svelte';

  interface Props {
    checked: boolean;
    /** Reads as what is true when it is on. */
    label: string;
    /** What it changes, in a sentence or two. */
    note?: string | undefined;
    disabled?: boolean;
    onchange?: (on: boolean) => void;
    /**
     * For a change that writes to the server and can be refused: false, and the switch goes back. What a switch shows is its
     * own until what it is bound to changes, and a refused change changes nothing there.
     */
    save?: (on: boolean) => Promise<boolean>;
  }
  let { checked = $bindable(), label, note, disabled = false, onchange, save }: Props = $props();

  const send = pressed<boolean>();
  async function flip() {
    const on = !checked;
    checked = on; // shown at once
    onchange?.(on);
    // Not over what it was bound to anew meanwhile.
    if (save) await send(!on, on, save, (had) => checked === on && (checked = had));
  }
</script>

<Row
  as="button"
  type="button"
  role="switch"
  class="switch"
  {label}
  {note}
  beside
  aria-checked={checked}
  {disabled}
  onclick={() => void flip()}
>
  <span class="track"><span class="knob"></span></span>
</Row>

<style>
  .track {
    display: block;
    width: 2.625rem;
    height: 1.625rem;
    padding: 0.1875rem;
    border-radius: 0.625rem;
    corner-shape: squircle;
    background: var(--glass-3);
  }
  .knob {
    display: block;
    width: 1.25rem;
    height: 1.25rem;
    border-radius: 0.4375rem;
    corner-shape: squircle;
    background: var(--ink-2);
    transition: transform var(--quick) var(--ease);
  }
  :global([aria-checked='true']) .track {
    background: var(--ink-1);
  }
  :global([aria-checked='true']) .knob {
    background: var(--on-ink);
    transform: translateX(1rem);
  }
</style>
