<script lang="ts">
  import { invalidate, notices, session, type BringMatch, type BroughtRow } from '../../../lib/api';
  import { later } from '../../../lib/api/later';
  import { about, amount, open, result, rowId, which, type Chosen } from '../../../lib/channels/bring';
  import { many } from '../../../lib/format/words';
  import { Button, Select } from '../../../lib/ui';
  import Item from '../Item.svelte';

  /** Favorites, lists and hidden groups of another app. What a name matches is chosen here, and nothing is saved before. */
  let text = $state('');
  let found = $state.raw<BringMatch>();
  let chosen = $state<Chosen>({});
  let busy = $state(false);
  let picker = $state<HTMLInputElement>();
  let who = $state(session.profile?.id ?? '');
  const people = $derived(session.boot?.profiles ?? []);
  const brings = $derived(found && result(found, chosen, who));
  const left = $derived(found ? open(found, chosen) : 0);

  async function file(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (f) text = await f.text();
  }
  async function look() {
    busy = true;
    try {
      found = await later.matchBrought(text);
      chosen = {};
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  async function save() {
    if (!brings) return;
    busy = true;
    try {
      await later.bring(brings);
      invalidate('library', 'scopes', 'home', 'guide', 'lists');
      notices.say(`Imported ${many(amount(brings), 'item')}.`, { kind: 'good' });
      found = undefined;
      text = '';
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet rows(list: BroughtRow[], at: number)}
  <ul>
    {#each list as r, k (k)}
      <li>
        <span class="t-label cut">{r.said}</span>
        {#if r.how === 'sure'}<span class="t-small ink-2 cut">{r.cards?.map(which).join('')}</span>
        {:else if r.how === 'none'}<span class="t-small ink-3">No match</span>
        {:else}
          <Select
            alone
            label="Match “{r.said}” to a channel"
            value={chosen[rowId(at, k)] ?? '?'}
            options={[
              { value: '?', label: 'Choose' },
              ...(r.cards ?? []).map((c) => ({
                value: c.key,
                label: c.title,
                note: about(c),
              })),
              { value: '', label: 'None of these' },
            ]}
            onchange={(v) => {
              if (v !== '?') chosen[rowId(at, k)] = v;
            }}
          />
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

{#if !found}
  <Item
    id="bring-from"
    title="Import favorites"
    note="Paste one channel name or number per line, or choose an M3U or JSON file. The file isn't kept."
  >
    <textarea class="t-body" rows="8" aria-label="Favorites" placeholder="US - CNN HD" bind:value={text}></textarea>
    <div class="do">
      <Button kind="primary" disabled={!text.trim()} {busy} onclick={() => void look()}>Find matches</Button>
      <input bind:this={picker} class="vh" type="file" accept=".txt,.m3u,.m3u8,.json" tabindex="-1" onchange={file} />
      <Button onclick={() => picker?.click()}>Choose file</Button>
    </div>
  </Item>
{:else}
  {#each found.lists as l, i (i)}
    <Item id="bring-{i}" title={l.for === 'hidden' ? 'Hidden' : l.for === 'favorites' ? 'Favorites' : l.name}>
      {@render rows(l.rows, i)}
    </Item>
  {/each}
  {#if found.groups.length}<Item id="bring-groups" title="Hidden groups">{@render rows(found.groups, -1)}</Item>{/if}
  {#if people.length > 1}
    <Select label="Import to profile" bind:value={who} options={people.map((p) => ({ value: p.id, label: p.name }))} />
  {/if}
  <div class="do">
    <Button kind="primary" disabled={!brings || !amount(brings)} {busy} onclick={() => void save()}>
      Add {many(brings ? amount(brings) : 0, 'item')}
    </Button>
    <Button kind="quiet" onclick={() => (found = undefined)}>Choose another list</Button>
    {#if left}<span class="t-small ink-2" role="status">
        {left} still to match. {left === 1 ? 'It is' : 'They are'} left out.
      </span>{/if}
  </div>
{/if}

<style>
  textarea {
    width: 100%;
    padding: var(--s12);
    border: 1px solid var(--line-1);
    border-radius: var(--round);
    background: var(--glass-2);
    color: var(--ink-1);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s12);
    margin-top: var(--s12);
  }
  ul {
    display: grid;
    gap: var(--s8);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    align-items: center;
    gap: var(--s12);
    min-height: 2.75rem;
  }
</style>
