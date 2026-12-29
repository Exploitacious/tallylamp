<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { ApiError, resync, session } from '../api';
  import { later } from '../api/later';
  import { opened } from '../api/lockends.svelte';
  import { focusFirst } from '../focus';
  import { Button, PinPad, Sheet } from '../ui';
  import { channelsShut, settingsShut } from './shut';

  interface Props {
    label: string;
    what: 'channels' | 'settings';
    key?: string | undefined;
    page?: boolean;
    ondone: (right: boolean) => void;
  }
  let { label, what, key, page = false, ondone }: Props = $props();
  let open = $state(true);
  let right = $state(false);

  /**
   * Somebody typed the PIN in another tab, or took the lock away: there is nothing to type any more. A page that was behind it is
   * there again. What was pressed is not done by itself, maybe hours later: that takes one more press.
   */
  const shut = $derived(what === 'settings' ? settingsShut() : channelsShut());
  let was = $state(false); // the server may have said so before this device knew
  const free = $derived(was && !shut);
  $effect(() => {
    if (shut) was = true;
  });
  let box = $state<HTMLElement>();
  $effect(() => {
    if (!free || right) return;
    if (page) done();
    else void tick().then(() => box && focusFirst(box));
  });
  function done() {
    right = true;
    open = false;
  }
  // Another person is here now, and none of this is theirs.
  const who = session.profile?.id;
  $effect(() => {
    if (session.profile?.id !== who) untrack(() => (open = false));
  });

  async function tried(pin: string) {
    try {
      opened(await later.unlock({ pin, what, ...(key ? { key } : {}) }));
    } catch (err) {
      if (err instanceof ApiError) return err.message;
      throw err;
    }
    done();
    look();
    return undefined;
  }
  /** What is open has changed: read again as it is now. */
  function look() {
    void session.refresh();
    if (what === 'channels') resync();
  }
</script>

<Sheet bind:open title="Adult PIN" size="s" over onclose={() => ondone(right)}>
  <div class="pin" bind:this={box}>
    {#if free && !right}
      <p class="t-body">This is unlocked now.</p>
      <Button kind="primary" data-autofocus onclick={done}>Continue</Button>
    {:else}<PinPad {label} onpin={tried} />{/if}
  </div>
</Sheet>

<style>
  .pin {
    display: grid;
    justify-items: center;
    gap: var(--s16);
  }
</style>
