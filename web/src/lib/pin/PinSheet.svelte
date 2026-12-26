<script lang="ts">
  import { ApiError, invalidate, session } from '../api';
  import { later } from '../api/later';
  import { closesIn } from '../channels/words';
  import { clock } from '../clock.svelte';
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
      const wait = closesIn(await later.unlock({ pin, what, ...(key ? { key } : {}) }), clock.now());
      if (wait) setTimeout(look, wait + 1000);
    } catch (err) {
      if (err instanceof ApiError) return err.message;
      throw err;
    }
    right = true;
    open = false;
    look();
    return undefined;
  }
  /** What is open has changed: by the PIN, or because its time is over. */
  function look() {
    void session.refresh();
    if (what === 'channels')
      invalidate('guide', 'home', 'scopes', 'channel', 'recordings', 'library', 'events', 'search');
  }
</script>

<Sheet bind:open title="A grown-up's PIN" size="s" over onclose={() => ondone(right)}>
  <div class="pin"><PinPad {label} onpin={tried} /></div>
</Sheet>

<style>
  .pin {
    display: grid;
    justify-items: center;
  }
</style>
