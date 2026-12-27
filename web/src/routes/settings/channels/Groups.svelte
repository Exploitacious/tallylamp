<script lang="ts">
  import { ApiError, notices, type Group, type GroupName, type GroupRules } from '../../../lib/api';
  import { later, laterData } from '../../../lib/api/later';
  import { again, channelsChanged } from '../../../lib/channels/edit';
  import { many } from '../../../lib/format/words';
  import { Button, Field, Icon, menu, Select, Switch } from '../../../lib/ui';
  import Item from '../Item.svelte';

  /** Groups for everybody in the house, how the provider's are named, and the order of all of them. */
  const page = laterData.groups();
  const groups = $derived(page.data?.groups ?? []);
  const rules = $derived(page.data?.rules);
  const own = $derived(groups.filter((g) => g.kind === 'house'));
  const others = $derived(groups.filter((g) => g.kind !== 'house' && g.kind !== 'lineup' && !g.gone));
  /** The provider has no such group any more. Its lock may hold for channels that are elsewhere now, or for nothing. */
  const lost = $derived(groups.filter((g) => g.gone));
  const holds = (g: Group): string =>
    !g.locked
      ? 'You renamed it'
      : g.count
        ? `Its lock is on ${many(g.count, 'channel')} in other groups now`
        : 'Its lock is on no channel that is here, only on what was recorded and watched';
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
    if (name && (await run(() => later.addGroup({ name }), `${name} is there for everybody. Copy channels to it.`)))
      made = '';
  }
  let renaming = $state<string>();
  let name = $state('');
  async function rename(g: Group) {
    if (await run(() => later.changeGroup(g.id, { name: name.trim() }))) renaming = undefined;
  }
  async function move(g: Group, by: number) {
    const ids = groups.map((x) => x.id);
    const i = ids.indexOf(g.id);
    ids.splice(i, 1);
    ids.splice(by < -1 ? 0 : by > 1 ? ids.length : Math.max(0, i + by), 0, g.id);
    await setRules({ by: 'hand', keys: ids });
  }
  function more(g: Group, at: Element) {
    menu.open(
      [
        { label: 'Rename', icon: 'edit', run: () => ((renaming = g.id), (name = g.name)) },
        g.named && {
          label: `Back to ${g.was}`,
          run: () => void run(() => later.changeGroup(g.id, { name: '' })),
        },
        {
          label: g.locked ? 'Take the lock off' : 'Lock',
          icon: 'lock',
          note: g.locked ? undefined : "Asks for a grown-up's PIN on shared screens",
          run: () => void run(() => later.changeGroup(g.id, { locked: !g.locked })),
        },
        {
          label: g.hidden ? 'Show it to me again' : 'Hide it for me',
          icon: 'close',
          run: () => void run(() => later.chooseScope(g.id, { hidden: !g.hidden })),
        },
        null,
        { label: 'To the top', run: () => void move(g, -2) },
        { label: 'Up', run: () => void move(g, -1) },
        { label: 'Down', run: () => void move(g, 1) },
        g.kind === 'house' && null,
        g.kind === 'house' && {
          label: 'Delete this group',
          icon: 'trash',
          note: 'Its channels stay where else they are',
          run: () =>
            void run(() => later.dropGroup(g.id)).then(
              (ok) =>
                ok &&
                notices.say(`${g.name} is gone.`, {
                  action: {
                    label: 'Undo',
                    run: () => void run(() => later.addGroup(again(g))),
                  },
                }),
            ),
        },
      ],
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
  let preview = $state.raw<GroupName[]>();
  $effect(() => {
    if (clean === undefined && strip === undefined) return void (preview = undefined);
    const ask = { clean: cleanNow, strip: words };
    let on = true;
    const wait = setTimeout(async () => {
      try {
        const names = await later.previewGroups(ask);
        if (on) preview = names.filter((n) => n.was !== n.name);
      } catch (err) {
        notices.fail(err);
      }
    }, 250);
    return () => ((on = false), clearTimeout(wait));
  });
  async function keep() {
    if (await setRules({ clean: cleanNow, strip: words })) clean = strip = undefined;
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
          {many(g.count, 'channel')}{g.was ? `, ${g.was}` : ''}{g.hidden ? ', hidden for you' : ''}
        </span>
      </span>
      <Button size="s" onclick={(e) => more(g, e.currentTarget)}>Change</Button>
    {/if}
  </li>
{/snippet}

<Item id="groups-own" title="Groups for everybody" note="Everybody here has them, and sees in them what they may.">
  {#if own.length}<ul data-nav="list">
      {#each own as g (g.id)}{@render line(g)}{/each}
    </ul>{/if}
  <form onsubmit={(e) => (e.preventDefault(), void add())}>
    <Field bind:value={made} label="New group" quiet placeholder="Kitchen, Sunday sports" maxlength={60} />
    <Button type="submit" icon="plus" disabled={!made.trim()}>Make it</Button>
  </form>
</Item>
{#if lost.length}
  <Item
    id="groups-lost"
    title="Groups the provider no longer has"
    note="What you changed about them is kept, in case they come back."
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
          <Button size="s" onclick={() => void run(() => later.dropGroup(g.id), `${g.name} is off the list.`)}>
            {g.locked ? 'Take the lock off' : 'Forget it'}
          </Button>
        </li>
      {/each}
    </ul>
  </Item>
{/if}
<Item id="groups-order">
  <Select
    label="Order of the groups"
    value={rules?.by ?? 'ours'}
    options={[
      { value: 'ours', label: 'As Tallylamp sorts them' },
      { value: 'name', label: 'By name' },
      { value: 'provider', label: 'As the provider has them' },
      { value: 'hand', label: 'In your order', note: 'Up and Down in the menu of a group' },
    ]}
    onchange={(by) => void setRules({ by })}
  />
</Item>
<Item id="groups-names" title="Names of the provider's groups">
  <Switch
    checked={cleanNow}
    label="Leave out countries and marks in front"
    note="USA | SPORTS HD reads Sports HD"
    onchange={(on) => (clean = on)}
  />
  <Field
    value={stripNow}
    oninput={(e) => (strip = e.currentTarget.value)}
    label="And whatever begins with"
    hint="Several with a comma between them"
  />
  {#if preview}
    <div class="preview" role="status">
      {#each preview.slice(0, 12) as n (n.id)}
        <p class="t-small"><span class="ink-3">{n.was}</span> {n.name}</p>
      {:else}<p class="t-small ink-2">All names stay as they are.</p>{/each}
      {#if preview.length > 12}<p class="t-small ink-2">and {preview.length - 12} more</p>{/if}
    </div>
    <div class="do">
      <Button kind="primary" onclick={() => void keep()}>Use these names</Button>
      <Button kind="quiet" onclick={() => (clean = strip = undefined)}>Leave them</Button>
    </div>
  {/if}
</Item>
<Item id="groups-all" title="All other groups">
  <ul data-nav="list">
    {#each all ? others : others.slice(0, 12) as g (g.id)}{@render line(g)}{/each}
  </ul>
  {#if others.length > 12 && !all}
    <Button onclick={() => (all = true)}>Show all {others.length}</Button>
  {/if}
</Item>

<style>
  ul {
    display: grid;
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
    flex: 1;
    min-width: 0;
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
</style>
