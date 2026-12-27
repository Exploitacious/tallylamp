<script lang="ts">
  import { ApiError, session } from '../lib/api';
  import { later } from '../lib/api/later';
  import { PinPad } from '../lib/ui';

  /** This device asks for an adult's PIN before the app opens (Settings, This device). */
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

<h1 class="t-display">Unlock Tallylamp</h1>
<PinPad label="Enter an adult profile's PIN." onpin={open} />
