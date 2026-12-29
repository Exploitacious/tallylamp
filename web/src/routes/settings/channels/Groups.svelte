<script lang="ts">
  import { ApiError, marks, notices, type Group, type GroupName, type GroupRules } from '../../../lib/api';
  import { later, laterData } from '../../../lib/api/later';
  import { remove, since, tell } from '../../../lib/api/turns';
  import { again, channelsChanged } from '../../../lib/channels/edit';
  import { many } from '../../../lib/format/words';
  import { read, standsWhile } from '../../../lib/holds.svelte';
  import { Button, Field, Icon, menu, Select, Skeleton, Switch, type MenuItems } from '../../../lib/ui';
  import Item from '../Item.svelte';
  import Unread from '../../../lib/ui/Unread.svelte';

  /** The household's groups, how the provider's are named, and the order of all of them. */
  const page = laterData.groups();
  const groups = $derived((page.data?.groups ?? []).filter((g) => !marks.gone(`group/${g.id}`)));
  const rules = $derived(page.data?.rules);
  const own = $derived(groups.filter((g) => g.kind === 'house'));
  const others = $derived(groups.filter((g) => g.kind !== 'house' && g.kind !== 'lineup' && !g.gone));
  /** The provider has no such group any more. Its lock may hold for channels that are elsewhere now, or for nothing. */
  const lost = $derived(groups.filter((g) => g.gone));
  const holds = (g: Group): string =>
    !g.locked
      ? 'Renamed by you'
      : g.count
        ? `Its lock now covers ${many(g.count, 'channel')} in other groups`
        : 'Its lock now covers only recordings and history';
  let all = $state(false);

  async function run(work: () => Promise<unknown>, say?: string) {
    try {
      await work();
      channelsChanged();
      if (say) notices.say(say, { kind: 'good' });
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    }
  }
  const setRules = (r: GroupRules) => run(async () => page.put(await later.setGroupRules(r)));

  let made = $state('');
  async function add() {
    const name = made.trim();
    if (name && (await run(() => later.addGroup({ name }), `Created ${name}. Add channels to it.`))) made = '';
  }
  let renaming = $state<string>();
  let name = $state('');
  /** The name the field opened with: left alone, nothing is written. */
  let was = '';
  async function rename(g: Group) {
    const to = name.trim();
    if (to === was || (await run(() => later.changeGroup(g.id, { name: to })))) renaming = undefined;
  }
  /**
   * Gone at once, deleted when Undo has passed: until then nothing about it is lost, its place in the order among it. A locked
   * one asks for the PIN, which belongs to the press: it goes at once, and Undo makes it again.
   */
  async function drop(g: Group) {
    if (!g.locked) {
      return remove({
        id: `group/${g.id}`,
        say: `Deleting ${g.name}.`,
        send: (o) => later.dropGroup(g.id, g.stamp, o).then(channelsChanged),
        stale: ['scopes'],
        moved: since(
          page,
          (all) => all.groups,
          [g],
          () => `${g.name} was changed meanwhile, so it was not deleted.`,
        ),
      });
    }
    const had = new Set(page.data?.groups.map((x) => x.id));
    // Refused when it is another by now than the one here: that one is read and shown.
    if (!(await run(() => later.dropGroup(g.id, g.stamp)))) return void page.refresh();
    const note = tell(`Deleted ${g.name}.`, () => void run(() => later.addGroup(again(g))), [`group/${g.id}`]);
    // Made again elsewhere: the Undo would make a second one. Only a household group that is new here is that; the
    // provider has groups of such names too.
    const anew = (x: Group) => x.kind === 'house' && x.name === g.name && !had.has(x.id);
    standsWhile(note, () => read(page, (all) => !all.groups.some(anew)));
  }
  let moving = Promise.resolve<unknown>(undefined);
  /** One after another: each is counted from the order the one before it left, or it would put that one back. */
  const move = (g: Group, by: number) => (moving = moving.then(() => shift(g, by)));
  async function shift(g: Group, by: number) {
    const ids = groups.map((x) => x.id);
    const i = ids.indexOf(g.id);
    ids.splice(i, 1);
    ids.splice(by < -1 ? 0 : by > 1 ? ids.length : Math.max(0, i + by), 0, g.id);
    // At an end already: the order, and what orders it, stay.
    if (ids.join() !== groups.map((x) => x.id).join()) await setRules({ by: 'hand', keys: ids });
  }
  function more(g: Group, at: Element) {
    const moved = () =>
      read(page, (all) => (all.groups.some((x) => x.id === g.id) ? undefined : `${g.name} was deleted meanwhile.`));
    const lines: MenuItems = [
      { label: 'Rename', icon: 'edit', run: () => ((renaming = g.id), (name = was = g.name)) },
      g.named && {
        label: `Restore name “${g.was}”`,
        run: () => void run(() => later.changeGroup(g.id, { name: '' })),
      },
      {
        label: g.locked ? 'Unlock' : 'Lock',
        icon: 'lock',
        note: g.locked ? undefined : 'Asks for an adult PIN on shared devices.',
        run: () => void run(() => later.changeGroup(g.id, { locked: !g.locked })),
      },
      {
        label: g.hidden ? 'Show for my profile' : 'Hide for my profile',
        icon: 'close',
        run: () => void run(() => later.chooseScope(g.id, { hidden: !g.hidden })),
      },
      null,
      { label: 'Move to top', run: () => void move(g, -2) },
      { label: 'Move up', run: () => void move(g, -1) },
      { label: 'Move down', run: () => void move(g, 1) },
      g.kind === 'house' && null,
      g.kind === 'house' && {
        label: 'Delete this group',
        icon: 'trash',
        note: 'Its channels stay in their other groups.',
        run: () => void drop(g),
      },
    ];
    menu.open(
      lines.map((line) => line && { ...line, moved }),
      { at, title: g.name },
    );
  }

  // The rule for the provider's names, shown before it counts.
  let clean = $state<boolean>();
  let strip = $state<string>();
  const cleanNow = $derived(clean ?? rules?.clean ?? false);
  const stripNow = $derived(strip ?? (rules?.strip ?? []).join(', '));
  const words = $derived(
    stripNow
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean),
  );
  /** Only what somebody changed here: the server keeps the rest as it is by now. */
  const changed = $derived<GroupRules>({
    ...(clean !== undefined && { clean }),
    ...(strip !== undefined && words.join() !== (rules?.strip ?? []).join() && { strip: words }),
  });
  /** The choice in words: what only reads the page anew asks for no other preview. */
  const choice = $derived(JSON.stringify(changed));
  let preview = $state.raw<GroupName[]>();
  let unread = $state('');
  let tries = $state(0);
  $effect(() => {
    void tries;
    // A preview belongs to the choice it stands beside: with another one it goes at once.
    preview = undefined;
    unread = '';
    if (choice === '{}') return;
    let on = true;
    const wait = setTimeout(async () => {
      try {
        const names = await later.previewGroups(JSON.parse(choice) as GroupRules);
        if (on) preview = names;
      } catch (err) {
        if (!(err instanceof ApiError)) throw err;
        if (on) unread = err.message;
      }
    }, 250);
    return () => ((on = false), clearTimeout(wait));
  });
  /** What would read otherwise than it does now. A name somebody gave stays. */
  const renamed = $derived(
    preview?.flatMap(({ id, was, name: to }) => {
      const g = groups.find((x) => x.id === id);
      return g && !g.named && g.name !== (to || was) ? [{ id, from: g.name, to: to || was }] : [];
    }),
  );
  async function keep() {
    if (await setRules(changed)) clean = strip = undefined;
  }
</script>

{#snippet line(g: Group)}
  <li>
    {#if renaming === g.id}
      <form onsubmit={(e) => (e.preventDefault(), void rename(g))}>
        <Field bind:value={name} label="Name" quiet maxlength={60} data-autofocus />
        <Button kind="primary" type="submit" disabled={!name.trim()}>Save</Button>
        <Button kind="quiet" onclick={() => (renaming = undefined)}>Cancel</Button>
      </form>
    {:else}
      <span class="words">
        <span class="name">
          <span class="t-label cut">{g.name}</span>
          {#if g.locked}<Icon name="lock" size={0.875} />{/if}
        </span>
        <span class="t-small ink-2 cut">
          {many(g.count, 'channel')}{g.was ? `, ${g.was}` : ''}{g.hidden ? ', hidden for your profile' : ''}
        </span>
      </span>
      <Button size="s" aria-label="Edit {g.name}" onclick={(e) => more(g, e.currentTarget)}>Edit</Button>
    {/if}
  </li>
{/snippet}

<!-- No form before what it changes is known: it would offer defaults of its own, and write them back. -->
{#if !page.data}
  {#if page.error}
    <Unread title="Couldn't load the groups" why={page.error.message} busy={page.busy} again={() => page.refresh()} />
  {:else}
    {#each [0, 1, 2, 3] as i (i)}<Skeleton kind="cell" h="3.25rem" />{/each}
  {/if}
{:else}
  <Item
    id="groups-own"
    title="Household groups"
    note="Everyone sees these, each profile only the channels it may watch."
  >
    {#if own.length}<ul data-nav="list">
        {#each own as g (g.id)}{@render line(g)}{/each}
      </ul>{/if}
    <form onsubmit={(e) => (e.preventDefault(), void add())}>
      <Field bind:value={made} label="New group" quiet placeholder="Kitchen, Sunday sports" maxlength={60} />
      <Button type="submit" icon="plus" disabled={!made.trim()}>Create group</Button>
    </form>
  </Item>
  {#if lost.length}
    <Item
      id="groups-lost"
      title="Unavailable groups"
      note="The provider no longer has these. Your changes are kept in case they return, until you remove them."
    >
      <ul data-nav="list">
        {#each lost as g (g.id)}
          <li>
            <span class="words">
              <span class="name">
                <span class="t-label cut">{g.name}</span>
                {#if g.locked}<Icon name="lock" size={0.875} />{/if}
              </span>
              <span class="t-small ink-2">{holds(g)}</span>
            </span>
            <Button size="s" onclick={() => void run(() => later.dropGroup(g.id, g.stamp), `Removed ${g.name}.`)}>
              {g.locked ? 'Unlock' : 'Remove'}
            </Button>
          </li>
        {/each}
      </ul>
    </Item>
  {/if}
  <Item id="groups-order">
    <Select
      label="Channel group order"
      value={rules?.by ?? 'ours'}
      options={[
        { value: 'ours', label: 'Default order' },
        { value: 'name', label: 'Alphabetical' },
        { value: 'provider', label: 'Provider order' },
        { value: 'hand', label: 'Custom order', note: "Use Move up and Move down in a group's menu." },
      ]}
      onchange={(by) => void setRules({ by })}
    />
  </Item>
  <Item id="groups-names" title="Provider group names">
    <Switch
      checked={cleanNow}
      label="Remove country codes and symbols"
      note="USA | SPORTS HD becomes Sports HD."
      onchange={(on) => (clean = on === (rules?.clean ?? false) ? undefined : on)}
    />
    <Field
      value={stripNow}
      oninput={(e) =>
        (strip = e.currentTarget.value === (rules?.strip ?? []).join(', ') ? undefined : e.currentTarget.value)}
      label="Other prefixes to remove"
      hint="Separate prefixes with commas."
    />
    {#if choice !== '{}'}
      {#if unread}
        <Unread title="Couldn't load the preview" why={unread} again={() => tries++} />
      {:else if !renamed}
        <Skeleton w="60%" />
      {:else}
        <div class="preview" role="status">
          {#each renamed.slice(0, 12) as n (n.id)}
            <p class="t-small"><span class="ink-3">{n.from}</span> {n.to}</p>
          {:else}<p class="t-small ink-2">No group names will change.</p>{/each}
          {#if renamed.length > 12}<p class="t-small ink-2">and {renamed.length - 12} more</p>{/if}
        </div>
      {/if}
      <div class="do">
        <Button kind="primary" disabled={!renamed} onclick={() => void keep()}>Apply names</Button>
        <Button kind="quiet" onclick={() => (clean = strip = undefined)}>Cancel</Button>
      </div>
    {/if}
  </Item>
  <Item id="groups-all" title="Other channel groups">
    <ul data-nav="list">
      {#each all ? others : others.slice(0, 12) as g (g.id)}{@render line(g)}{/each}
    </ul>
    {#if others.length > 12 && !all}
      <!-- In a box of its own, or it takes the whole width of the row. -->
      <div><Button onclick={() => (all = true)}>Show all {others.length}</Button></div>
    {/if}
  </Item>
{/if}

<style>
  ul {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3.25rem;
  }
  .words {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .name {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  form {
    display: flex;
    flex: 1;
    align-items: end;
    gap: var(--s8);
  }
  form > :global(:first-child) {
    flex: 1;
  }
  .preview {
    display: grid;
    gap: 2px;
    margin: var(--s12) 0;
  }
  .do {
    display: flex;
    gap: var(--s8);
  }
  /* Large text on a phone: the buttons go under what they are about. */
  @media (max-width: 18rem) {
    li,
    form {
      flex-wrap: wrap;
    }
    .words,
    form > :global(:first-child) {
      flex-basis: 8rem;
    }
  }
</style>
