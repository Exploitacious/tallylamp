<script lang="ts">
  import { untrack } from 'svelte';
  import { api, data, notices, type GuideChannel } from '../../../lib/api';
  import { laterData } from '../../../lib/api/later';
  import { Pages } from '../../../lib/api/pages.svelte';
  import { Choice } from '../../../lib/channels/choice.svelte';
  import { changeMany } from '../../../lib/channels/edit';
  import { count, many } from '../../../lib/format/words';
  import { Button, Field, Icon, IconButton, menu, Plate, Select, Switch, VirtualRows } from '../../../lib/ui';
  import { router } from '../../../router';
  import ChangeSheet from '../../../channel/ChangeSheet.svelte';

  /** Many channels at once: into a group, out of sight, locked, or their listings moved. */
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
  // What was ticked stays while somebody looks for the next one. "All" was all of the list that was there.
  $effect(() => {
    void [scope, q, bare];
    untrack(() => (choice.leave(), load.need(0, 20)));
  });
  let stale = $state(0);
  let changing = $state(false);
  let one = $state<string>();
  const groups = laterData.groups();
  const said = $derived(many(choice.count, 'channel'));

  async function run(c: Omit<Parameters<typeof changeMany>[0], 'keys' | 'where'>, say: string) {
    if (await changeMany({ ...choice.said, ...c }, say)) {
      choice.clear();
      stale++;
    }
  }
  function into(at: Element) {
    const lists = (scopes.data ?? []).filter((s) => s.id.startsWith('list:'));
    menu.open(
      [
        { label: 'Your favorites', icon: 'star', run: () => void run({ set: {}, into: ['fav'] }, `${said} added.`) },
        ...lists.map((l) => ({
          label: l.name,
          note: 'Yours',
          run: () => void run({ set: {}, into: [l.id] }, `${said} copied to ${l.name}.`),
        })),
        ...(groups.data?.groups ?? [])
          .filter((g) => g.kind === 'house')
          .map((g) => ({
            label: g.name,
            note: 'For everybody',
            run: () => void run({ set: {}, into: [g.id] }, `${said} copied to ${g.name}.`),
          })),
      ],
      { at, title: 'Copy to' },
    );
  }
  function more(at: Element) {
    menu.open(
      [
        { label: 'Hide them for me', icon: 'close', run: () => void run({ set: { hidden: true } }, `${said} hidden.`) },
        { label: 'Bring them back', run: () => void run({ set: { hidden: false } }, `${said} back in your lists.`) },
        null,
        { label: 'Lock them', icon: 'lock', run: () => void run({ set: { locked: true } }, `${said} locked.`) },
        { label: 'Take the lock off', run: () => void run({ set: { locked: false } }, `${said} open again.`) },
        null,
        ...[60, 30, -30, -60].map((m) => ({
          label: `Listings ${Math.abs(m)} min ${m > 0 ? 'later' : 'earlier'}`,
          run: () => void run({ set: { shift: m } }, `The listings of ${said} are moved.`),
        })),
        {
          label: 'Listings as the guide has them',
          run: () => void run({ set: { shift: 0 } }, 'The listings are back.'),
        },
        null,
        {
          label: 'Back to the original',
          note: 'Name, number, logo, listings and lock',
          run: () => void run({ set: {}, reset: true }, `${said} as the provider has them again.`),
        },
      ],
      { at, title: said },
    );
  }
  $effect(() => {
    if (load.problem) notices.fail(load.problem);
  });
</script>

<div class="top">
  <Select
    label="List"
    bind:value={scope}
    options={(scopes.data ?? []).map((s) => ({ value: s.id, label: s.name, note: count(s.count) }))}
  />
  <Field bind:value={words} label="Filter" quiet icon="search" placeholder="Name, number or city" clear />
  <Switch bind:checked={bare} label="Only channels without listings" />
</div>
<div class="bar">
  <span class="t-label" role="status">{choice.count ? `${said} chosen` : many(load.total, 'channel')}</span>
  {#if choice.count}
    <Button size="s" icon="plus" onclick={(e) => into(e.currentTarget)}>Copy to</Button>
    <Button size="s" onclick={(e) => more(e.currentTarget)}>More</Button>
    <Button size="s" kind="quiet" onclick={() => choice.clear()}>None</Button>
  {:else if load.total}
    <Button size="s" onclick={() => choice.all()}>Choose all {count(load.total)}</Button>
  {/if}
</div>
{#key `${scope} ${q} ${bare} ${stale}`}
  <VirtualRows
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
            <span class="t-label cut">{c.name}</span>
            {#if c.lock}<Icon name="lock" size={0.875} />{/if}
          </button>
          <IconButton
            icon="edit"
            label="Change {c.name}"
            {tabindex}
            onclick={() => ((one = c.key), (changing = true))}
          />
        {/if}
      </div>
    {/snippet}
  </VirtualRows>
{/key}
<ChangeSheet bind:open={changing} of={one} />

<style>
  .top {
    display: grid;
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
</style>
