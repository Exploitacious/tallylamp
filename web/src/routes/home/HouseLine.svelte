<script lang="ts">
  import { part } from '../../lib/part';
  import { house } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { keys } from '../../lib/focus';
  import { look } from '../../lib/look.svelte';
  import { Icon, Lamp } from '../../lib/ui';
  import { lampOf, lineWords } from '../../frame/words';

  /*
   * What the house is doing, in words, over Home. A phone's bar has room for the lamp alone, so there it is said here, unless the
   * lead is about the same thing. On every screen: somebody waits at the TV, and a TV that has no name yet.
   */
  interface Props {
    /** The key of what leads. */
    lead: string | undefined;
  }
  let { lead }: Props = $props();
  const line = $derived(house.line);
  const words = $derived(
    look.frame === 'phone' && !line.mine && !line.taken && (!lead || line.card?.key !== lead)
      ? lineWords(line, clock.minute)
      : '',
  );
</script>

{#if line.taken?.waiting}
  {#await part(() => import('../../frame/Taken.svelte')) then m}<m.default taken={line.taken} />{/await}
{:else if words}
  <button type="button" class="t-label" onclick={() => keys.press('h')}>
    <!-- When a recording ends is read whole. -->
    <Lamp state={lampOf(line, house.prompts)} size={0.75} /><span class={['num', 'grow', { cut: !line.recording }]}>
      {words}
    </span>
    <Icon name="right" size={1} />
  </button>
{/if}
{#if line.unnamed}
  {#await part(() => import('../../frame/NameDevice.svelte')) then m}
    {#if line.unnamed}<m.default device={line.unnamed} />{/if}
  {/await}
{/if}

<style>
  button {
    display: flex;
    align-items: center;
    gap: var(--s8);
    min-height: 2.75rem;
    padding: 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
    text-align: left;
  }
  .grow {
    flex: 1;
  }
</style>
