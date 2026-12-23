<script lang="ts">
  /** A number that is nudged, not typed: works the same with a thumb, a mouse and a remote. */
  interface Props {
    value: number;
    label: string;
    note?: string | undefined;
    min: number;
    max: number;
    step?: number;
    /** The number in words: "40 GB", "10 s". */
    words?: (v: number) => string;
    onchange?: (v: number) => void;
  }
  let { value, label, note, min, max, step = 1, words = String, onchange }: Props = $props();
  const uid = $props.id();
  /** To the next whole step, so a value from elsewhere falls into line. */
  function by(dir: 1 | -1) {
    const next = dir > 0 ? Math.floor(value / step + 1) * step : Math.ceil(value / step - 1) * step;
    const to = Math.min(max, Math.max(min, next));
    if (to !== value) onchange?.(to);
  }
</script>

<div class="stepper" role="group" aria-labelledby="{uid}-l">
  <span class="words">
    <span id="{uid}-l" class="t-label">{label}</span>
    {#if note}<span class="t-small ink-2">{note}</span>{/if}
  </span>
  <span class="does">
    <button type="button" class="t-head" aria-label="Less: {label}" disabled={value <= min} onclick={() => by(-1)}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8h10" /></svg>
    </button>
    <output class="t-label num" aria-live="polite">{words(value)}</output>
    <button type="button" class="t-head" aria-label="More: {label}" disabled={value >= max} onclick={() => by(1)}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8h10M8 3v10" /></svg>
    </button>
  </span>
</div>

<style>
  .stepper {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s24);
    min-height: calc(var(--control) + 0.25rem);
    padding: var(--s4) 0;
  }
  .words {
    display: grid;
    gap: 0.125rem;
  }
  .does {
    display: flex;
    align-items: center;
    flex: none;
    gap: var(--s4);
  }
  button {
    display: grid;
    place-items: center;
    width: calc(var(--control) - 0.25rem);
    height: calc(var(--control) - 0.25rem);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  button:disabled {
    opacity: 0.4;
    cursor: default;
  }
  svg {
    width: 1rem;
    height: 1rem;
  }
  path {
    stroke: currentColor;
    stroke-width: 1.75;
  }
  output {
    min-width: 4.75rem;
    text-align: center;
  }
  @media (hover: hover) {
    button:not(:disabled):hover {
      background: var(--glass-3);
    }
  }
</style>
