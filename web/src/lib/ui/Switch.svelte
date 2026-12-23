<script lang="ts">
  interface Props {
    checked: boolean;
    label: string;
    /** What it changes, in one line. */
    note?: string | undefined;
    disabled?: boolean;
    onchange?: (on: boolean) => void;
  }
  let { checked = $bindable(), label, note, disabled = false, onchange }: Props = $props();
</script>

<button
  type="button"
  role="switch"
  class="switch"
  aria-checked={checked}
  {disabled}
  onclick={() => {
    checked = !checked;
    onchange?.(checked);
  }}
>
  <span class="words">
    <span class="t-label">{label}</span>{#if note}<span class="t-small ink-2">{note}</span>{/if}
  </span>
  <span class="track"><span class="knob"></span></span>
</button>

<style>
  .switch {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s24);
    width: 100%;
    min-height: calc(var(--control) + 0.25rem);
    padding: var(--s4) 0;
    border-radius: var(--round);
  }
  .words {
    display: grid;
    gap: 0.125rem;
  }
  .track {
    flex: none;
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
  [aria-checked='true'] .track {
    background: var(--ink-1);
  }
  [aria-checked='true'] .knob {
    background: var(--on-ink);
    transform: translateX(1rem);
  }
  .switch:disabled {
    opacity: 0.45;
    cursor: default;
  }
</style>
