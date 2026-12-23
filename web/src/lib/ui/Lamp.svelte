<script lang="ts" module>
  /** free: nothing on the line. on: something is. asking: a person is being asked. unknown: it cannot be seen. */
  export type LampState = 'free' | 'on' | 'asking' | 'unknown';
</script>

<script lang="ts">
  interface Props {
    state: LampState;
    /** Size in rem. */
    size?: number;
    /** Said to a screen reader; leave out when words sit beside it. */
    label?: string | undefined;
  }
  let { state, size = 0.75, label }: Props = $props();
</script>

<svg
  viewBox="0 0 16 16"
  style:width="{size}rem"
  style:height="{size}rem"
  role={label ? 'img' : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : 'true'}
>
  <circle class={['ring', { show: state === 'free' }]} cx="8" cy="8" r="5.6" />
  <circle class={['ring gap', { show: state === 'unknown' }]} cx="8" cy="8" r="5.6" />
  <g class={['lit', { show: state === 'asking' }]}>
    <circle class="ring" cx="8" cy="8" r="5.6" />
    <path d="M8 1.5a6.5 6.5 0 0 1 0 13z" />
  </g>
  <circle class={['lit disc', { show: state === 'on' }]} cx="8" cy="8" r="7" />
</svg>

<style>
  svg {
    flex: none;
  }
  svg > * {
    opacity: 0;
    transition: opacity var(--quick) var(--ease);
  }
  svg > .show {
    opacity: 1;
  }
  .ring {
    fill: none;
    stroke: currentColor;
    stroke-width: 2.6;
  }
  .gap {
    stroke-dasharray: 4.4 4.4;
  }
  .lit {
    color: var(--lamp);
    fill: var(--lamp);
  }
  .lit .ring {
    fill: none;
  }
</style>
