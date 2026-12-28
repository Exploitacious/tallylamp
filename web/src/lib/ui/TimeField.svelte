<script lang="ts">
  import { clock } from '../clock.svelte';
  import { hourTime } from '../format/time';
  import { look } from '../look.svelte';
  import Field from './Field.svelte';
  import Stepper from './Stepper.svelte';

  /**
   * A time of day, "21:05". Typed, or nudged with a remote: a browser's time field takes nothing from one, whose arrows move
   * the focus and whose OK it does not answer.
   */
  interface Props {
    value: string;
    label: string;
    /** As this person writes the time. */
    h24?: boolean;
    hint?: string | undefined;
    required?: boolean;
    /** May be left empty, which then means this. */
    empty?: string;
  }
  let { value = $bindable(), label, h24 = false, hint, required = false, empty }: Props = $props();
  const at = $derived(/^(\d\d):(\d\d)/.exec(value));
  const hour = $derived(at ? Number(at[1]) : -1);
  const minute = $derived(at ? Number(at[2]) : 0);
  const two = (n: number) => String(n).padStart(2, '0');
  const set = (h: number, m: number) => (value = h < 0 ? '' : `${two(h)}:${two(m)}`);
  const hours = (h: number) => (h < 0 ? (empty ?? 'Not set') : hourTime(new Date(2026, 0, 1, h).getTime() / 1000, h24));
</script>

{#if look.remote}
  <div class="time">
    <Stepper
      label="{label}, hour"
      value={hour}
      min={empty !== undefined || hour < 0 ? -1 : 0}
      max={23}
      words={hours}
      onchange={(h) => set(hour < 0 ? new Date(clock.now() * 1000).getHours() : h, minute)}
    />
    {#if at}
      <Stepper
        label="{label}, minutes"
        value={minute}
        min={0}
        max={55}
        step={5}
        words={two}
        onchange={(m) => set(hour, m)}
      />
    {/if}
    {#if hint}<p class="t-small ink-2">{hint}</p>{/if}
  </div>
{:else}
  <Field {label} type="time" bind:value {hint} {required} clear={empty !== undefined} />
{/if}

<style>
  .time {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
  }
  /* Level with the field or list that stands beside it. */
  .time > :global(.setting:first-child) {
    min-height: 0;
    padding-top: 0;
  }
</style>
