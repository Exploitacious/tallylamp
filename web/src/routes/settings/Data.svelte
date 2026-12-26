<script lang="ts">
  import { ApiError, invalidate, notices, session } from '../../lib/api';
  import { forgetAll } from '../../lib/api/persist';
  import { Button } from '../../lib/ui';
  import Item from './Item.svelte';
  import { exportUrl, later } from '../../lib/api/later';

  let file = $state.raw<{ name: string; body: unknown; people: string[] }>();
  let wrong = $state<string>();
  let busy = $state(false);
  let sure = $state(false);
  let input = $state<HTMLInputElement>();

  /** Reads the file here first: what it holds is said before anything is replaced. */
  async function chosen(f: File | undefined) {
    file = undefined;
    wrong = undefined;
    if (!f) return;
    try {
      const body = JSON.parse(await f.text()) as { format?: number; tables?: { profiles?: { name?: unknown }[] } };
      if (!body.format || !Array.isArray(body.tables?.profiles)) throw new Error('no profiles');
      file = { name: f.name, body, people: body.tables.profiles.map((p) => String(p.name)) };
    } catch (err) {
      console.info('not an export', err);
      wrong = `${f.name} isn't an export from Tallylamp. Nothing was changed.`;
    } finally {
      if (input) input.value = '';
    }
  }
  async function bring() {
    if (!file) return;
    busy = true;
    try {
      await later.importAll(file.body);
      file = undefined;
      await session.refresh(); // everybody is new: it asks who is watching
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.message;
    } finally {
      busy = false;
    }
  }
  async function clear() {
    busy = true;
    try {
      await later.forgetHistory();
      invalidate('history', 'library', 'home');
      notices.say('Your history is empty.', { kind: 'good' });
      sure = false;
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  async function forget() {
    await forgetAll();
    location.reload();
  }
</script>

{#if !session.kid}
  <section>
    <h2 class="t-head">The whole house</h2>
    <Item
      id="export"
      title="Export"
      note="Everybody's favorites, lists, history and places, as one file. The house password and the server's login are not in it."
    >
      <div><Button icon="fetch" href={exportUrl()} download>Save a file</Button></div>
    </Item>
    <Item id="import" title="Import" note="Puts such a file back, in place of what is here now.">
      <input
        bind:this={input}
        class="vh"
        type="file"
        accept="application/json,.json"
        tabindex="-1"
        aria-hidden="true"
        onchange={(e) => void chosen(e.currentTarget.files?.[0])}
      />
      {#if file}
        <p class="t-body">
          {file.name} has {file.people.join(', ')}. Everyone here now, and all they saved, is replaced. This can't be
          undone, so export first if in doubt.
        </p>
        <div class="do">
          <Button kind="primary" {busy} onclick={() => void bring()}>Replace everything</Button>
          <Button kind="quiet" onclick={() => (file = undefined)}>Leave it as it is</Button>
        </div>
      {:else}
        <div><Button onclick={() => input?.click()}>Choose a file</Button></div>
      {/if}
      {#if wrong}<p class="t-label" role="alert">{wrong}</p>{/if}
    </Item>
  </section>
{/if}
<section>
  <h2 class="t-head">{session.profile?.name ?? 'You'}</h2>
  <Item
    id="clear"
    title="Clear your history"
    note="Takes away the list of what you watched. Your places, favorites and watchlist stay."
  >
    <div class="do">
      {#if sure}
        <Button icon="trash" {busy} onclick={() => void clear()}>Yes, clear it</Button>
        <Button kind="quiet" onclick={() => (sure = false)}>Keep it</Button>
      {:else}
        <Button onclick={() => (sure = true)}>Clear it</Button>
      {/if}
    </div>
  </Item>
  <Item
    id="kept"
    title="Forget what this screen keeps"
    note="The last answers are kept here so the app opens at once. This drops them and loads everything again."
  >
    <div><Button onclick={() => void forget()}>Start fresh</Button></div>
  </Item>
</section>

<style>
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
</style>
