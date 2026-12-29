<script lang="ts">
  import { untrack } from 'svelte';
  import { api, data, notices, type GuideChannel } from '../../../lib/api';
  import { later, laterData } from '../../../lib/api/later';
  import { Pages } from '../../../lib/api/pages.svelte';
  import { Choice } from '../../../lib/channels/choice.svelte';
  import { changeMany } from '../../../lib/channels/edit';
  import { count, many } from '../../../lib/format/words';
  import {
    Button,
    Field,
    Icon,
    IconButton,
    menu,
    Plate,
    Select,
    Skeleton,
    Switch,
    VirtualRows,
    type MenuItems,
  } from '../../../lib/ui';
  import Unread from '../../../lib/ui/Unread.svelte';
  import { router } from '../../../router';
  import ChangeSheet from '../../../channel/ChangeSheet.svelte';

  /** Many channels at once: into a group, hidden, locked, or their listings moved. */
  const scopes = data.scopes();
  let scope = $state(router.match?.query.get('list') ?? 'all');
  // Somebody may have taken "All channels" out of their lists.
  $effect(() => {
    if (scopes.data?.length && !scopes.data.some((s) => s.id === scope)) scope = 'mine';
  });
  let words = $state('');
  let q = $state('');
  let bare = $state(false);
  $effect(() => {
    const next = words.trim();
    const wait = setTimeout(() => (q = next), 150);
    return () => clearTimeout(wait);
  });
  const load = $derived.by(() => {
    const [s, w, b] = [scope, q, bare];
    return new Pages<GuideChannel>(async (offset, limit, o) => {
      // By names, as the change of all of them goes: what is on would be other channels a minute later.
      const g = await api.guide({ scope: s, q: w, names: true, bare: b, offset, limit, hours: 1 }, o);
      return { total: g.total, items: g.channels };
    });
  });
  const choice = new Choice(
    () => ({ scope, q, bare }),
    () => load.total,
  );
  // An edit here or on another screen: the names, numbers and order of what is loaded are old.
  $effect(() => load.hear('guide'));
  // What was ticked stays while somebody looks for the next one. "All" was all of the list that was there.
  $effect(() => {
    void [scope, q, bare];
    untrack(() => (choice.leave(), load.need(0, 20)));
  });
  // A line that was taken out of "all" can leave the list, and then it takes nothing off the number. Which of them are
  // still in it only the server knows, also of lines nobody has scrolled to: it is asked after each reading of the list.
  $effect(() => {
    void load.total;
    if (!load.behind) untrack(() => void recount());
  });
  async function recount() {
    const which = choice.said;
    if (!which.except) return;
    try {
      const r = await later.countChannels({ ...which, set: {} });
      // Not for another list, chosen while the answer was on its way.
      if (JSON.stringify(choice.said.where) === JSON.stringify(which.where))
        choice.away = which.except.length - (r.excepted ?? 0);
    } catch (err) {
      choice.clear(); // a number that may be wrong is not offered
      notices.fail(err);
    }
  }
  let changing = $state(false);
  let one = $state<string>();
  // The row with the focus can go, as one that no longer matches the filter does: the focus then stands on the one in its
  // place, or on the filter when none is left.
  let filter = $state<HTMLInputElement>();
  let rows = $state<{ go(i: number): boolean }>();
  let at = $state(0);
  $effect(() => {
    const last = load.total - 1;
    if (changing || !one) return;
    // After the sheet has given the focus back, which it does when it has left.
    const wait = setTimeout(() => {
      if (document.activeElement === document.body && !rows?.go(Math.min(at, last))) filter?.focus();
    }, 300);
    return () => clearTimeout(wait);
  });
  const groups = laterData.groups();
  const said = $derived(many(choice.count, 'channel'));

  type Change = Omit<Parameters<typeof changeMany>[0], 'keys' | 'where' | 'except'>;
  /**
   * The channels a menu was opened on, and how many its words say: more or fewer by then, and it closes. "All" goes by
   * the list, which may hold others in the same number once it has changed: then it closes too.
   */
  function taken() {
    const [which, n] = [choice.said, choice.count];
    return {
      said: many(n, 'channel'),
      moved: () =>
        choice.count === n && !(which.where && load.behind) ? undefined : 'The list of channels was changed meanwhile.',
      run: async (c: Change, say: string) => {
        if (await changeMany({ ...which, ...c }, say)) choice.clear();
      },
    };
  }
  function into(at: Element) {
    const { said, moved, run } = taken();
    const lists = (scopes.data ?? []).filter((s) => s.id.startsWith('list:'));
    const lines: MenuItems = [
      {
        label: 'Favorites',
        icon: 'star',
        run: () => void run({ set: {}, into: ['fav'] }, `Added ${said} to Favorites.`),
      },
      ...lists.map((l) => ({
        label: l.name,
        note: 'Your channel list',
        run: () => void run({ set: {}, into: [l.id] }, `Added ${said} to ${l.name}.`),
      })),
      ...(groups.data?.groups ?? [])
        .filter((g) => g.kind === 'house')
        .map((g) => ({
          label: g.name,
          note: 'Household group',
          run: () => void run({ set: {}, into: [g.id] }, `Added ${said} to ${g.name}.`),
        })),
    ];
    menu.open(
      lines.map((line) => line && { ...line, moved }),
      { at, title: 'Add to' },
    );
  }
  function more(at: Element) {
    const { said, moved, run } = taken();
    const lines: MenuItems = [
      {
        label: 'Hide for my profile',
        icon: 'close',
        run: () => void run({ set: { hidden: true } }, `Hid ${said} for your profile.`),
      },
      {
        label: 'Show for my profile',
        run: () => void run({ set: { hidden: false } }, `Showing ${said} again.`),
      },
      null,
      { label: 'Lock channels', icon: 'lock', run: () => void run({ set: { locked: true } }, `Locked ${said}.`) },
      { label: 'Unlock channels', run: () => void run({ set: { locked: false } }, `Unlocked ${said}.`) },
      null,
      ...[
        { m: 60, say: '1 hour later' },
        { m: 30, say: '30 minutes later' },
        { m: -30, say: '30 minutes earlier' },
        { m: -60, say: '1 hour earlier' },
      ].map((s) => ({
        label: `Move listings ${s.say}`,
        run: () => void run({ set: { shift: s.m } }, `Moved the listings of ${said}.`),
      })),
      {
        label: 'Reset listing times',
        run: () => void run({ set: { shift: 0 } }, `Reset the listing times of ${said}.`),
      },
      null,
      {
        label: 'Restore channel defaults',
        note: 'Resets name, number, logo, listing times and lock.',
        run: () => void run({ set: {}, reset: true }, `Restored the defaults of ${said}.`),
      },
    ];
    menu.open(
      lines.map((line) => line && { ...line, moved }),
      { at, title: said },
    );
  }
  $effect(() => {
    const [failed, why] = [load, load.problem];
    // Untracked: a notice reads the others, and the effect would run itself.
    if (why) untrack(() => notices.fail(why, { label: 'Try again', run: () => failed.retry() }));
  });
</script>

<div class="top">
  {#if scopes.data}
    <Select
      label="List"
      bind:value={scope}
      onchange={(list) => router.query({ list: list === 'all' ? undefined : list, at: undefined })}
      options={scopes.data.map((s) => ({ value: s.id, label: s.name, note: count(s.count) }))}
    />
  {:else if scopes.error}
    <Unread
      title="Couldn't load your lists"
      why={scopes.error.message}
      busy={scopes.busy}
      again={() => scopes.refresh()}
    />
  {:else}
    <Skeleton w="12rem" />
  {/if}
  <Field
    bind:value={words}
    bind:el={filter}
    label="Filter"
    quiet
    icon="search"
    placeholder="Name, number or city"
    clear
  />
  <Switch bind:checked={bare} label="Show only channels without listings" />
</div>
<div class="bar" data-sticks={choice.count ? '' : undefined}>
  <span class="t-label" role="status">
    {#if choice.count}{said} selected
    {:else if load.known}{many(load.total, 'channel')}
    {:else if load.problem}Couldn't load the channels. {load.problem.message}
    {:else}Loading channels…{/if}
  </span>
  {#if choice.count}
    <Button size="s" icon="plus" onclick={(e) => into(e.currentTarget)}>Add to</Button>
    <Button size="s" onclick={(e) => more(e.currentTarget)}>More</Button>
    <Button size="s" kind="quiet" onclick={() => choice.clear()}>Clear selection</Button>
  {:else if load.problem && !load.known}
    <Button size="s" onclick={() => load.retry()}>Try again</Button>
  {:else if load.total}
    <Button size="s" onclick={() => choice.all()}>Select all {count(load.total)}</Button>
  {/if}
</div>
{#if choice.count && !groups.data && groups.error}
  <Unread
    title="Couldn't load the household groups"
    why={groups.error.message}
    busy={groups.busy}
    again={() => groups.refresh()}
  />
{/if}
{#key `${scope} ${q} ${bare}`}
  <VirtualRows
    bind:this={rows}
    bind:at
    total={load.total}
    get={load.get}
    height={3.75}
    label="Channels"
    name="channels"
    onrange={(a, b) => load.need(a, b)}
  >
    {#snippet row(c, { tabindex })}
      <div class={['row', { chosen: c && choice.has(c.key) }]}>
        {#if c}
          <button
            type="button"
            class="pick"
            role="checkbox"
            aria-checked={choice.has(c.key)}
            {tabindex}
            onclick={() => choice.toggle(c.key)}
          >
            <span class="box">
              {#if choice.has(c.key)}<Icon name="check" size={0.875} />{/if}
            </span>
            <Plate name={c.name} logo={c.logo} plate={c.plate} hue={c.hue} width={3.5} />
            <span class="num t-small ink-3">{c.number || ''}</span>
            <span class="t-label cut-2">{c.name}</span>
            {#if c.lock}<Icon name="lock" size={0.875} />{/if}
          </button>
          <IconButton icon="edit" label="Edit {c.name}" {tabindex} onclick={() => ((one = c.key), (changing = true))} />
        {/if}
      </div>
    {/snippet}
  </VirtualRows>
{/key}
<ChangeSheet bind:open={changing} of={one} />

<style>
  .top {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s12);
  }
  .bar {
    position: sticky;
    top: var(--bar);
    z-index: 1;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
    min-height: 3.25rem;
    padding: var(--s8) 0;
    background: var(--glass-0);
  }
  /* The arrows of a remote travel down the left edge: a button alone at the far end is passed by on the way down and up. */
  :global([data-remote]) .bar > span {
    order: 1;
    margin: 0;
  }
  /* Large text on a narrow phone: it takes a third of the window, so it stays only while there is a selection. */
  @media (max-width: 19rem) {
    .bar:not([data-sticks]) {
      position: static;
    }
  }
  .bar > span {
    margin-right: auto;
  }
  .row {
    display: flex;
    align-items: center;
    height: 3.5rem;
    border-radius: var(--round);
  }
  .chosen {
    background: var(--glass-2);
  }
  .pick {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--s12);
    min-width: 0;
    height: 100%;
    padding: 0 var(--s8);
    border-radius: var(--round);
    text-align: left;
  }
  .box {
    display: grid;
    flex: none;
    place-items: center;
    width: 1.25rem;
    height: 1.25rem;
    border: 1px solid var(--ink-3);
    border-radius: 3px;
  }
  .num {
    min-width: 2rem;
  }
  /* On the narrowest the logo gives way to the name, which is what is being chosen and edited. */
  @media (max-width: 359px) {
    .pick > :global(.plate) {
      display: none;
    }
  }
  /* Large text on a phone: the logo and the number leave a name no letters, and the button stops growing. */
  @media (max-width: 18rem) {
    .pick {
      gap: var(--s8);
      padding: 0 0.125rem;
    }
    .pick > :global(.plate),
    .num {
      display: none;
    }
    .pick > .t-label {
      overflow-wrap: anywhere;
    }
    .row > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
</style>
