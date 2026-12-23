<script lang="ts">
  import type { Unnamed } from '../lib/api';
  import { nameDevice } from '../lib/house/taken';
  import { Button, Field } from '../lib/ui';

  /** Asked once, the first time a TV app nobody has named is on: every sentence about it is better with a name. */
  interface Props {
    device: Unnamed;
  }
  let { device }: Props = $props();
  const USUAL = ['Living room TV', 'Bedroom TV', 'Kitchen TV'];
  let own = $state(false);
  let name = $state('');
  let busy = $state(false);
  async function give(n: string) {
    busy = true;
    await nameDevice(device.addr, n.trim());
    busy = false;
  }
</script>

<section>
  <div class="words">
    <p class="t-label">What is this TV?</p>
    <p class="t-small ink-2">
      An app that is not Tallylamp is on, and nobody has given it a name yet. With one, the house can say where it is.
    </p>
  </div>
  {#if own}
    <form
      onsubmit={(e) => {
        e.preventDefault();
        if (name.trim()) void give(name);
      }}
    >
      <Field bind:value={name} label="Its name" maxlength={60} data-autofocus />
      <Button kind="primary" type="submit" {busy}>Save</Button>
    </form>
  {:else}
    <div class="do" data-nav="row">
      {#each USUAL as n (n)}<Button size="s" {busy} onclick={() => void give(n)}>{n}</Button>{/each}
      <Button size="s" onclick={() => (own = true)}>Another name</Button>
      <Button size="s" kind="quiet" onclick={() => void give('')}>Don't ask</Button>
    </div>
  {/if}
</section>

<style>
  section {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12) var(--s24);
    padding: var(--s16);
    border-radius: var(--round);
    box-shadow: inset 0 0 0 1px var(--line-1);
    background: var(--glass-1);
  }
  .words {
    display: grid;
    gap: var(--s4);
    max-width: 34rem;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  form {
    display: flex;
    align-items: flex-end;
    gap: var(--s8);
  }
  form > :global(.field) {
    flex: 1;
  }
</style>
