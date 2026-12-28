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
     * For a change that writes to the server and can be refused. Answers once `checked` says what the server has since:
     * until then the switch shows what was pressed, and from then on `checked` again.
     */
    save?: (on: boolean) => Promise<boolean>;
  }
  let { checked = $bindable(), label, note, disabled = false, onchange, save }: Props = $props();

  const send = pressed();
  let mine = $state<boolean>();
  const shown = $derived(mine ?? checked);
  async function flip() {
    const on = !shown;
    // Shown at once either way.
    if (save) mine = on;
    else checked = on;
    onchange?.(on);
    if (save)
      await send(
        () => save(on),
        () => (mine = undefined),
      );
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
  aria-checked={shown}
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
