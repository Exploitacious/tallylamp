<script lang="ts">
  import { invalidate, notices, session, type Prefs } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { tell } from '../../lib/api/turns';
  import { standsWhile } from '../../lib/holds.svelte';
  import { clock } from '../../lib/clock.svelte';
  import { later, laterData } from '../../lib/api/later';
  import { many } from '../../lib/format/words';
  import { Button, Row, Select, Skeleton, Switch } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { shows } from './facts.svelte';
  import Item from './Item.svelte';

  /** How the lists of the guide are for this person: their order, favorites in front, and what they took out of them. */
  const hidden = laterData.hidden();
  const p = $derived(session.prefs);
  const set = (change: Partial<Prefs>) => void setPrefs(change);
  async function count() {
    const before = session.prefs.watchedFrom ?? 0;
    const from = Math.floor(clock.now());
    if (!(await setPrefs({ watchedFrom: from }))) return;
    const note = tell('Channel watch time reset.', () => set({ watchedFrom: before }), []);
    // Reset again on another device: the Undo would write over that.
    standsWhile(note, () => session.prefs.watchedFrom === from);
  }
  async function back(key: string, name: string) {
    try {
      await later.hideMany([key], false);
      invalidate('scopes', 'guide', 'library', 'home', 'browse', 'shelves');
      notices.say(`${name} is shown again.`, { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
</script>

<section>
  <h2 class="t-head">Guide lists</h2>
  <Item id="favs-first">
    <Switch
      checked={!!p.favsFirst}
      label="Show favorites first in all lists"
      onchange={(on) => set({ favsFirst: on })}
    />
  </Item>
  <Item id="groups-by">
    <Select
      label="Channel group order"
      value={p.groupsBy ?? ''}
      options={[
        { value: '', label: 'Household order' },
        { value: 'ours', label: 'Default order' },
        { value: 'name', label: 'Alphabetical' },
        { value: 'provider', label: 'Provider order' },
        ...(p.groupsBy === 'hand' ? [{ value: 'hand', label: 'Custom order' }] : []),
      ]}
      onchange={(groupsBy) => set({ groupsBy })}
    />
  </Item>
  <Item id="watch-time">
    <Row
      label="Reset channel watch time"
      note="Most watched will rank channels using only the time you watch from now on. Your viewing history stays."
    >
      <Button onclick={() => void count()}>Reset</Button>
    </Row>
  </Item>
  {#if !hidden.data && hidden.error}
    <Item id="hidden-lists" title="Hidden groups">
      <Unread
        title="Couldn't load the hidden groups"
        why={hidden.error.message}
        busy={hidden.busy}
        again={() => hidden.refresh()}
      />
    </Item>
  {:else if !hidden.data}
    <Skeleton w="40%" />
  {:else if shows('hidden-lists')}
    <Item id="hidden-lists" title="Hidden groups">
      <ul data-nav="list">
        {#each hidden.data.groups as g (g.key)}
          <li>
            <span class="t-label cut">{g.name}</span>
            <span class="t-small ink-2">{g.count ? many(g.count, 'channel') : ''}</span>
            <Button size="s" aria-label="Show {g.name}" onclick={() => void back(g.key, g.name)}>Show</Button>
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
