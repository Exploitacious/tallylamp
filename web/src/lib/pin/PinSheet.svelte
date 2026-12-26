<script lang="ts">
  import { ApiError, invalidate, session } from '../api';
  import { later } from '../api/later';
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
      await later.unlock({ pin, what, ...(key ? { key } : {}) });
    } catch (err) {
      if (err instanceof ApiError) return err.message;
      throw err;
    }
    right = true;
    open = false;
    void session.refresh(); // what is open now, and what is on the line
    if (what === 'channels')
      invalidate('guide', 'home', 'scopes', 'channel', 'recordings', 'library', 'events', 'search');
    return undefined;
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
