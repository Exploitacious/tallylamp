<script lang="ts">
  import { ApiError, invalidate, notices, session } from '../../lib/api';
  import { forgetAll } from '../../lib/api/persist';
  import { Button } from '../../lib/ui';
  import { shows } from './facts.svelte';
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
      wrong = `${f.name} isn't a Tallylamp backup. Nothing was changed.`;
    } finally {
      if (input) input.value = '';
    }
  }
  /**
   * A link is followed, not asked: where the server wants an adult PIN first, it would save the refusal as the file. So the PIN
   * comes first there.
   */
  let pinned = false;
  async function download(e: MouseEvent) {
    const l = session.boot?.locks;
    const asks = !!l && ((l.settings && !l.door) || (l.any && l.asks && !l.open));
    if (!asks || pinned) return void (pinned = false);
    e.preventDefault();
    const link = e.currentTarget as HTMLAnchorElement;
    const { askPin } = await import('../../lib/pin');
    if (!(await askPin('Enter an adult PIN to download a backup.', 'settings'))) return;
    pinned = true;
    link.click();
  }
  async function bring() {
    if (!file) return;
    busy = true;
    try {
      await later.importAll(file.body);
      file = undefined;
      await session.refresh(); // every profile is new: it asks who is watching
      // Where there is one profile it is picked again by itself, and nothing else would show that it worked. Said after,
      // because what was said to the profile before goes with it.
      notices.say('Backup restored.', { kind: 'good' });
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
      notices.say('Viewing history cleared.', { kind: 'good' });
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

{#if shows('export')}
  <section>
    <h2 class="t-head">All profiles</h2>
    <Item
      id="export"
      title="Export data"
      note="Every profile's favorites, channel lists, viewing history and saved places in one file. Passwords and the provider login are not in it."
    >
      <div>
        <Button icon="fetch" href={exportUrl()} download onclick={(e) => void download(e)}>Download backup</Button>
      </div>
    </Item>
    <Item
      id="import"
      title="Restore from backup"
      note="Replaces every profile, and the household's settings, channel changes, guides and recordings, with what a backup holds. The provider login and household password stay."
    >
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
          {file.name} holds {file.people.join(', ')}. Restoring it replaces every profile, channel change, guide,
          recording and household setting here. This can't be undone, so download a backup first.
        </p>
        <div class="do">
          <Button kind="primary" {busy} onclick={() => void bring()}>Replace with this backup</Button>
          <Button kind="quiet" onclick={() => (file = undefined)}>Cancel</Button>
        </div>
      {:else}
        <div><Button onclick={() => input?.click()}>Choose file</Button></div>
      {/if}
      {#if wrong}<p class="t-label" role="alert">{wrong}</p>{/if}
    </Item>
  </section>
{/if}
<section>
  <h2 class="t-head">{session.profile?.name ?? 'You'}</h2>
  <Item
    id="clear"
    title="Clear viewing history"
    note="Removes the list of what you watched. Your places, favorites and watchlist stay."
  >
    <div class="do">
      {#if sure}
        <Button icon="trash" {busy} onclick={() => void clear()}>Confirm clear history</Button>
        <Button kind="quiet" onclick={() => (sure = false)}>Cancel</Button>
      {:else}
        <Button onclick={() => (sure = true)}>Clear history</Button>
      {/if}
    </div>
  </Item>
</section>
<section>
  <h2 class="t-head">This device</h2>
  <Item
    id="kept"
    title="Clear local cache"
    note="Removes what this device keeps so the app can open quickly, then reloads it."
  >
    <div><Button onclick={() => void forget()}>Clear cache and reload</Button></div>
  </Item>
</section>

<style>
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
</style>
