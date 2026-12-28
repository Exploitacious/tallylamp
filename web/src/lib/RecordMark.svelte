<script lang="ts">
  import { recordingWords, type RecordState } from './record';
  import { Icon } from './ui';

  /**
   * The mark of a recording, the same wherever one is planned: a disc while it is made, a ring while it is to come or keeps only a
   * part, and the sign of something to decide when it lost its time. Its words are read out; `said` where they stand beside it anyway.
   */
  interface Props {
    state: RecordState;
    said?: boolean;
  }
  let { state, said = false }: Props = $props();
  const words = $derived(recordingWords(state));
</script>

<span class="record {state}" title={said ? undefined : words}>
  {#if state === 'conflict'}<Icon name="warn" size={0.875} />{/if}
  {#if !said}<span class="vh">{words}</span>{/if}
</span>

<style>
  .record {
    display: inline-block;
    flex: none;
    width: 0.5625rem;
    height: 0.5625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  /* A part of it is no full disc, also while it runs. */
  .scheduled,
  .waiting,
  .part,
  .parting {
    background: none;
    box-shadow: inset 0 0 0 2px var(--lamp);
  }
  /* Red is for the air and for recording: this one is neither. */
  .conflict {
    display: inline-flex;
    width: auto;
    height: auto;
    background: none;
    color: var(--warn);
  }
</style>
