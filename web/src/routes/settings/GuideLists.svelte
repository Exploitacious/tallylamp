<script lang="ts">
  import { invalidate, notices, session, type Prefs } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { later, laterData } from '../../lib/api/later';
  import { many } from '../../lib/format/words';
  import { Button, Select, Switch } from '../../lib/ui';
  import Item from './Item.svelte';

  /** How the lists of the guide are for this person: their order, favorites in front, and what they took out of them. */
  const hidden = laterData.hidden();
  const p = $derived(session.prefs);
  async function set(change: Partial<Prefs>, say?: string) {
    try {
      session.prefs = await later.savePrefs({ ...session.prefs, ...change });
      invalidate('scopes', 'guide');
      if (say) notices.say(say, { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
  async function back(key: string, name: string) {
    try {
      await later.hideMany([key], false);
      invalidate('scopes', 'guide', 'library', 'home', 'browse', 'shelves');
      notices.say(`${name} is back in your lists.`, { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
</script>

<section>
  <h2 class="t-head">Lists in the guide</h2>
  <Item id="favs-first">
    <Switch
      checked={!!p.favsFirst}
      label="Favorites first in every list"
      onchange={(on) => void set({ favsFirst: on })}
    />
  </Item>
  <Item id="groups-by" also={hidden.data && !hidden.data.groups.length ? 'hidden-lists' : ''}>
    <Select
      label="Order of the lists"
      value={p.groupsBy ?? ''}
      options={[
        { value: '', label: 'As the house has them' },
        { value: 'ours', label: 'As Tallylamp sorts them' },
        { value: 'name', label: 'Groups by name' },
        { value: 'provider', label: 'Groups as the provider has them' },
        ...(p.groupsBy === 'hand' ? [{ value: 'hand', label: 'In your own order' }] : []),
      ]}
      onchange={(groupsBy) => void set({ groupsBy })}
    />
  </Item>
  <Item id="watch-time" note="Lists sorted by most watched begin to count anew. Your history stays.">
    <Button onclick={() => void set({ watchedFrom: Math.floor(clock.now()) }, 'Counting from now on.')}>
      Start the watch time over
    </Button>
  </Item>
  {#if hidden.data?.groups.length}
    <Item id="hidden-lists" title="Lists you hid">
      <ul data-nav="list">
        {#each hidden.data.groups as g (g.key)}
          <li>
            <span class="t-label cut">{g.name}</span>
            <span class="t-small ink-2">{g.count ? many(g.count, 'channel') : ''}</span>
            <Button size="s" onclick={() => void back(g.key, g.name)}>Bring it back</Button>
          </li>
        {/each}
      </ul>
    </Item>
  {/if}
</section>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3rem;
  }
  li > :global(button) {
    margin-left: auto;
  }
</style>
