<script lang="ts">
  import Row from './Row.svelte';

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
    // The button that is off can still be pressed: a value past an end does not come back by it.
    if (dir > 0 ? value >= max : value <= min) return;
    const next = dir > 0 ? Math.floor(value / step + 1) * step : Math.ceil(value / step - 1) * step;
    const to = Math.min(max, Math.max(min, next));
    if (to !== value) onchange?.(to);
  }
</script>

<!-- At an end a button says that it is off and keeps the focus: one that is disabled drops it, and a remote is nowhere. -->
<Row {label} {note} {uid}>
  <span class="stepper" role="group" aria-labelledby="{uid}-l" aria-describedby={note ? `${uid}-n` : undefined}>
    <button type="button" aria-label="Less: {label}" aria-disabled={value <= min} onclick={() => by(-1)}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8h10" /></svg>
    </button>
    <output class="t-value num" aria-live="polite">{words(value)}</output>
    <button type="button" aria-label="More: {label}" aria-disabled={value >= max} onclick={() => by(1)}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8h10M8 3v10" /></svg>
    </button>
  </span>
</Row>

<style>
  .stepper {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s4);
  }
  button {
    display: grid;
    flex: none;
    place-items: center;
    /* At large text on a narrow phone the buttons stop growing, so the value between them keeps its line. */
    width: min(max(calc(var(--control) - 0.25rem), var(--hit)), max(44px, 18vw));
    height: max(calc(var(--control) - 0.25rem), var(--hit));
    border-radius: var(--round);
    background: var(--glass-2);
  }
  button[aria-disabled='true'] {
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
  /* Large text wraps between the two buttons rather than pushing one off the page. */
  output {
    flex: 1 1 5rem;
    min-width: 0;
    text-align: center;
    overflow-wrap: anywhere;
  }
  @media (hover: hover) {
    button:not([aria-disabled='true']):hover {
      background: var(--glass-3);
    }
  }
</style>
