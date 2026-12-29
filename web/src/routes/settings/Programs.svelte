<script lang="ts">
  import { ApiError, BASE, notices, type AccessToken } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { Button, Field, IconButton, Select, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';
  import { later } from '../../lib/api/later';

  /** API keys an adult gives to other programs at home. A key is shown once, right after it was made. */
  let keys = $state.raw<AccessToken[]>();
  let made = $state.raw<AccessToken>();
  let name = $state('');
  let scope = $state('read');
  let busy = $state(false);
  let unread = $state('');
  const read = () => {
    unread = '';
    return later.tokens().then(
      (k) => (keys = k),
      (e: Error) => (keys ? notices.fail(e) : (unread = e.message)),
    );
  };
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
      notices.say('Copied the key.', { kind: 'good' });
    } catch {
      notices.say("Can't copy automatically. Select the key and copy it by hand.", { kind: 'warn' });
    }
  }
  /** The key whose revoking is being asked about. */
  let sure = $state<string>();
  async function drop(k: AccessToken) {
    sure = undefined;
    try {
      await later.removeToken(k.id);
      if (made?.id === k.id) made = undefined;
      await read();
      notices.say(`Revoked the API key for ${k.name}.`, { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
  const CAN: Record<string, string> = { read: 'Read only', control: 'Read and control' };
  const address = new URL(`${BASE}api/state`, location.origin).href;
</script>

<section>
  <Item id="keys-programs" title="API access">
    <p class="t-body ink-2">
      Home Assistant and scripts can check what is playing and what is scheduled; with control access they can also
      play, stop and record. The address is <code>{address}</code>, and docs/INTEGRATIONS.md has examples.
    </p>
    <form onsubmit={make}>
      <Field label="Integration name" placeholder="Home Assistant" maxlength={40} bind:value={name} />
      <Select
        label="Permissions"
        value={scope}
        onchange={(v) => (scope = v)}
        options={[
          { value: 'read', label: 'Read only', note: 'What is playing, on which devices, and what records next.' },
          { value: 'control', label: 'Read and control', note: 'Also play, pause, stop and record.' },
        ]}
      />
      <div><Button kind="primary" type="submit" disabled={!name.trim()} {busy}>Create API key</Button></div>
    </form>
    {#if made?.secret}
      <div class="made" role="status">
        <p class="t-label">API key for {made.name}. Copy it now: it is never shown again.</p>
        <code class="secret">{made.secret}</code>
        <div><Button icon="copy" onclick={() => void copy(made!.secret!)}>Copy key</Button></div>
      </div>
    {/if}
  </Item>
</section>

<section>
  <h2 class="t-head">Active API keys</h2>
  {#if unread}
    <Unread title="Couldn't load the API keys" why={unread} again={read} />
  {:else if !keys}
    <Skeleton kind="text" w="14rem" />
  {:else if !keys.length}
    <p class="t-body ink-2">No API keys yet.</p>
  {:else}
    <ul>
      {#each keys as k (k.id)}
        <li>
          {#if sure === k.id}
            <div class="ask">
              <p class="t-label">Revoke the API key for {k.name}?</p>
              <p class="t-small ink-2">{k.name} stops working until you give it a new key.</p>
            </div>
            <span class="do">
              <Button size="s" onclick={() => void drop(k)}>Revoke</Button>
              <Button size="s" kind="quiet" onclick={() => (sure = undefined)}>Cancel</Button>
            </span>
          {:else}
            <div>
              <p class="t-label">{k.name}</p>
              <p class="t-small ink-2 num">
                {CAN[k.scope] ?? ''}, {k.lastUsed ? `used ${midway(ago(k.lastUsed, clock.minute))}` : 'never used'}
              </p>
            </div>
            <IconButton icon="trash" label="Revoke the API key for {k.name}" onclick={() => (sure = k.id)} />
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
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
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
    min-height: 3.25rem;
    box-shadow: 0 1px var(--line-1);
  }
  li > div {
    flex: 1;
    min-width: 0;
  }
  /* The question keeps a line to be read on: the buttons go below it where both do not fit. */
  li > .ask {
    flex-basis: 14rem;
  }
  /* Large text on a phone: the button stops growing, so that the key's name has the line. */
  @media (max-width: 18rem) {
    li > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
</style>
