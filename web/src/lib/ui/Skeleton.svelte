<script lang="ts">
  interface Props {
    /** text: a line of type. tube: something that plays. cell: data. */
    kind?: 'text' | 'tube' | 'cell';
    /** CSS sizes. A text line takes the height of its type. */
    w?: string;
    h?: string | undefined;
    ratio?: string | undefined;
  }
  let { kind = 'text', w = '100%', h, ratio }: Props = $props();
</script>

<!-- Still, on purpose: nothing pulses while a person waits. It only appears when the wait is long enough to notice. -->
<span class={kind} aria-hidden="true" style:width={w} style:height={h} style:aspect-ratio={ratio}></span>

<style>
  span {
    display: block;
    max-width: 100%;
    background: var(--glass-2);
    animation: late 160ms 140ms linear backwards;
  }
  .text {
    height: 0.72em;
    margin-block: 0.28em;
    border-radius: 2px;
  }
  .tube {
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-1);
  }
  .cell {
    height: var(--row);
    border-radius: var(--cell);
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
</style>
