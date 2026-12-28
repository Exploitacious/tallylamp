<script lang="ts">
  import { ApiError, resync, session } from '../api';
  import { later } from '../api/later';
  import { opened } from '../api/lockends.svelte';
  import { PinPad, Sheet } from '../ui';

  interface Props {
    label: string;
    what: 'channels' | 'settings';
    key?: string | undefined;
    ondone: (right: boolean) => void;
  }
  let { label, what, key, ondone }: Props = $props();
  let open = $state(true);
  let right = false;

  async function tried(pin: string) {
    try {
      opened(await later.unlock({ pin, what, ...(key ? { key } : {}) }));
    } catch (err) {
      if (err instanceof ApiError) return err.message;
      throw err;
    }
    right = true;
    open = false;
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
  <div class="pin"><PinPad {label} onpin={tried} /></div>
</Sheet>

<style>
  .pin {
    display: grid;
    justify-items: center;
  }
</style>
