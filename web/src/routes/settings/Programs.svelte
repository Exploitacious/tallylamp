<script lang="ts">
  import { ApiError, BASE, notices, type AccessToken } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { Button, Field, IconButton, Select, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import { later } from '../../lib/api/later';

  /** Keys an adult gives to other programs of the house. A key is shown once, right after it was made. */
  let keys = $state.raw<AccessToken[]>();
  let made = $state.raw<AccessToken>();
  let name = $state('');
  let scope = $state('read');
  let busy = $state(false);
  const read = () => later.tokens().then((k) => (keys = k), notices.fail);
  $effect(() => void read());

  async function make(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      made = await later.addToken(name.trim(), scope);
      name = '';
      await read();
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      notices.say('Copied.', { kind: 'good' });
    } catch {
      notices.say("This browser won't copy it. Select it and copy it by hand.", { kind: 'warn' });
    }
  }
  async function drop(k: AccessToken) {
    try {
      await later.removeToken(k.id);
      if (made?.id === k.id) made = undefined;
      await read();
      notices.say(`${k.name} can't use its key anymore.`, { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
  const CAN: Record<string, string> = { read: 'Can look', control: 'Can look and act' };
  const address = new URL(`${BASE}api/state`, location.origin).href;
</script>

<section>
  <Item id="keys-programs">
    <p class="t-body ink-2">
      Home Assistant or a script can ask what is on and where, and with a key that may act, play something on a screen,
      stop it, or record. It asks at <code>{address}</code>. How is written in docs/INTEGRATIONS.md.
    </p>
    <form onsubmit={make}>
      <Field label="Who is it for" placeholder="Home Assistant" maxlength={40} bind:value={name} />
      <Select
        label="What it may do"
        value={scope}
        onchange={(v) => (scope = v)}
        options={[
          { value: 'read', label: 'Look', note: 'What is on, where, and what records next' },
          { value: 'control', label: 'Look and act', note: 'Also play, pause, stop and record' },
        ]}
      />
      <div><Button kind="primary" type="submit" disabled={!name.trim()} {busy}>Make a key</Button></div>
    </form>
    {#if made?.secret}
      <div class="made" role="status">
        <p class="t-label">The key for {made.name}. It is shown only now.</p>
        <code class="secret">{made.secret}</code>
        <div><Button icon="copy" onclick={() => void copy(made!.secret!)}>Copy it</Button></div>
      </div>
    {/if}
  </Item>
</section>

<section>
  <h2 class="t-head">Keys in use</h2>
  {#if !keys}
    <Skeleton kind="text" w="14rem" />
  {:else if !keys.length}
    <p class="t-body ink-2">None yet.</p>
  {:else}
    <ul>
      {#each keys as k (k.id)}
        <li>
          <div>
            <p class="t-label cut">{k.name}</p>
            <p class="t-small ink-2 num">
              {CAN[k.scope] ?? ''}, {k.lastUsed ? `used ${midway(ago(k.lastUsed, clock.minute))}` : 'never used'}
            </p>
          </div>
          <IconButton icon="trash" label="Take back the key of {k.name}" onclick={() => void drop(k)} />
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  form,
  .made {
    display: grid;
    gap: var(--s16);
    max-width: 30rem;
    margin-top: var(--s16);
  }
  .made {
    gap: var(--s8);
  }
  code {
    font: inherit;
    color: var(--ink-1);
    overflow-wrap: anywhere;
  }
  .secret {
    padding: var(--s12);
    background: var(--glass-2);
    border-radius: var(--round);
    user-select: all;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
    min-height: 3.25rem;
    box-shadow: 0 1px var(--line-1);
  }
  li > div {
    min-width: 0;
  }
</style>
