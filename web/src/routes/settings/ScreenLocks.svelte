<script lang="ts">
  import { ApiError, notices, session, type LockRules } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { LOCK_TIMES } from '../../lib/channels/words';
  import { Button, Select, Switch } from '../../lib/ui';
  import Item from './Item.svelte';

  /** Where this screen asks for a grown-up's PIN, and how long one is good for. */
  const l = $derived(session.boot?.locks);
  async function set(r: Partial<LockRules>) {
    const me = session.screen?.id;
    if (!me) return;
    try {
      await later.setLocks(me, r);
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    }
    await session.refresh();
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
    <h2 class="t-head">A grown-up's PIN</h2>
    {#if !l.pin}<p class="t-body ink-2">No grown-up has a PIN yet. Give one a PIN under People first.</p>{/if}
    <Item id="pin-time">
      <Select
        label="A PIN is good for"
        value={String(l.minutes)}
        options={LOCK_TIMES}
        onchange={(v) => void set({ minutes: Number(v) })}
      />
    </Item>
    <Item id="pin-start">
      <Switch checked={l.start} label="Ask before Tallylamp opens here" onchange={(on) => void set({ start: on })} />
    </Item>
    <Item id="pin-settings">
      <Switch
        checked={l.settings}
        label="Ask before the house's settings"
        onchange={(on) => void set({ settings: on })}
      />
    </Item>
    {#if l.open || (l.settings && l.door)}
      <Button onclick={() => void relock()}>Lock again now</Button>
    {/if}
  </section>
{/if}
