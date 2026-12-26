<script lang="ts">
  import { ApiError, session } from '../lib/api';
  import { later } from '../lib/api/later';
  import { PinPad } from '../lib/ui';

  /** This screen asks for a grown-up's PIN before the app opens (Settings, This screen). */
  async function open(pin: string) {
    try {
      await later.unlock({ pin, what: 'app' });
    } catch (err) {
      if (err instanceof ApiError) return err.message;
      throw err;
    }
    await session.refresh(true);
    return undefined;
  }
</script>

<h1 class="t-display">Hello</h1>
<PinPad label="A grown-up's PIN opens Tallylamp on this screen." onpin={open} />
