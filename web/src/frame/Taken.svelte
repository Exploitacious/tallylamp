<script lang="ts">
  import type { LineTaken } from '../lib/api';
  import { giveBack } from '../lib/house/taken';
  import { Button, Lamp } from '../lib/ui';

  /** The connection is kept from the TV it was taken from: what is known about whether anybody waits there, and the way back. */
  interface Props {
    taken: LineTaken;
  }
  let { taken }: Props = $props();
  let busy = $state(false);
  async function back() {
    busy = true;
    await giveBack();
    busy = false;
  }
</script>

<section class={{ waiting: taken.waiting }} aria-live="polite">
  <Lamp state={taken.waiting ? 'asking' : 'on'} size={0.875} />
  <div>
    <p class="t-label">{taken.say}</p>
    <p class="t-small ink-2 num">{taken.note}</p>
  </div>
  {#if taken.back}<Button size="s" kind={taken.waiting ? 'primary' : 'plain'} {busy} onclick={() => void back()}>
      Return connection
    </Button>{/if}
</section>

<style>
  section {
    display: flex;
    align-items: center;
    gap: var(--s12);
    padding: var(--s12) var(--s16);
    border-radius: var(--round);
    box-shadow: inset 0 0 0 1px var(--line-1);
    background: var(--glass-1);
  }
  div {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
</style>
