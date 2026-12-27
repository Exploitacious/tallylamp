<script lang="ts">
  import { ApiError, notices, session, type LockRules } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { LOCK_TIMES, openFor } from '../../lib/channels/words';
  import { clock } from '../../lib/clock.svelte';
  import { Button, Select, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';

  /** Where this device asks for an adult's PIN, and how long one is remembered. */
  const l = $derived(session.boot?.locks);
  const open = $derived(l ? openFor(l, clock.minute) : []);
  // What closes by itself is read again when it does, so that the page does not go on offering to close it.
  $effect(() => {
    const times = [l?.until, l?.doorUntil].filter((t): t is number => !!t);
    if (!times.length) return;
    const wait = setTimeout(() => void session.refresh(), Math.max(0, Math.min(...times) - clock.now()) * 1000 + 1000);
    return () => clearTimeout(wait);
  });
  async function set(r: Partial<LockRules>): Promise<boolean> {
    const me = session.screen?.id;
    if (!me) return false;
    let taken = true;
    try {
      await later.setLocks(me, r);
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      taken = false;
    }
    await session.refresh();
    return taken;
  }
  /** Said when it did not work: whoever pressed it walks away believing that what they opened is shut. */
  async function relock() {
    try {
      await later.relock();
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    }
    await session.refresh();
  }
</script>

{#if l}
  <section>
    <h2 class="t-head">Adult PIN</h2>
    {#if !l.pin}
      <p class="t-body ink-2">
        To turn on a lock, first give an adult profile a PIN in <a
          href={router.href('settings', { section: 'people' })}
        >
          Profiles
        </a>.
      </p>
    {/if}
    <Item id="pin-time">
      <Select
        label="Remember PIN for"
        note="With Ask every time, a PIN opens one channel. Household settings still stay open for 10 minutes."
        value={String(l.minutes)}
        options={LOCK_TIMES}
        save={(v) => set({ minutes: Number(v) })}
      />
    </Item>
    <Item id="pin-start">
      <Switch
        checked={l.start}
        label="Require a PIN at startup"
        note="Asks for an adult PIN before Tallylamp opens on this device."
        save={(on) => set({ start: on })}
      />
    </Item>
    <Item id="pin-settings">
      <Switch
        checked={l.settings}
        label="Require a PIN for household settings"
        note="Asks for an adult PIN before the settings under Household open on this device."
        save={(on) => set({ settings: on })}
      />
    </Item>
    {#if open.length}
      {#each open as line (line)}<p class="t-body ink-2">{line}</p>{/each}
      <Button onclick={() => void relock()}>Lock now</Button>
    {/if}
  </section>
{/if}
