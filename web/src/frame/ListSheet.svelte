<script lang="ts">
  import { data, marks, notices, type Scope } from '../lib/api';
  import { many } from '../lib/format/words';
  import { createList, editList } from '../lib/api/acts';
  import { lists } from '../lib/lists.svelte';
  import { Button, Field, Icon, Pending, Sheet, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  /** Two small questions about lists: which one a channel goes on, and what a list is called. */
  const library = data.library();
  const all = $derived((library.data?.lists ?? []).filter((l) => !marks.gone(`list/${l.id}`)));
  const adding = $derived(lists.adding);
  const naming = $derived(lists.naming);
  /** Starts from the name the list has, or from nothing; typing takes over. */
  let name = $derived(naming?.name ?? '');
  let busy = $state(false);

  const has = (l: Scope) => (adding?.keys ?? []).filter((k) => l.keys?.includes(k)).length;
  const mark = (l: Scope) => (has(l) === 0 ? 'false' : has(l) === adding?.keys.length ? 'true' : 'mixed');
  /** Put on or taken off the list as it is by then: the sheet may show one from before somebody else's change. */
  function toggle(l: Scope) {
    if (!adding) return;
    const mine = adding.keys;
    const out = has(l) === mine.length;
    const edit = ({ keys = [] }: Scope) => ({
      keys: out ? keys.filter((k) => !mine.includes(k)) : [...keys, ...mine.filter((k) => !keys.includes(k))],
    });
    void pending.track(
      editList(
        l,
        edit,
        mine.map((k) => `list/${l.id}/${k}`),
      ),
    );
  }
  const pending = new Pending();
  async function create(e: SubmitEvent) {
    e.preventDefault();
    const called = name.trim();
    if (!called || !adding || busy) return;
    busy = true;
    const sent = createList(called, adding.keys);
    void pending.track(sent.then(Boolean));
    const made = await sent;
    busy = false;
    if (!made) return;
    notices.say(adding.keys.length ? `Added ${adding.what} to ${called}.` : `Created ${called}.`, { kind: 'good' });
    lists.adding = undefined;
    name = '';
  }
  async function rename(e: SubmitEvent) {
    e.preventDefault();
    const called = name.trim();
    const list = naming;
    if (!called || !list || busy) return;
    if (called !== list.name) {
      busy = true;
      // The name alone: the sheet has been open a while, and the channels it began with may not be the list's any more.
      const done = await pending.track(editList(list, () => ({ name: called })));
      busy = false;
      if (!done) return; // the sheet stays, with the name that was typed
    }
    if (lists.naming === list) lists.naming = undefined;
  }
</script>

<Sheet
  bind:open={() => !!adding, (v) => !v && (lists.adding = undefined)}
  title={adding?.keys.length ? `Add ${adding.what} to a list` : 'New channel list'}
  size="s"
  settle={pending.settle}
>
  {#if adding?.keys.length && !library.data}
    {#if library.error}
      <Unread
        title="Couldn't load your channel lists"
        why={library.error.message}
        busy={library.busy}
        again={() => library.refresh()}
      />
    {:else}<Skeleton w="60%" />{/if}
  {:else if adding?.keys.length && all.length}
    <div class="all" data-nav="list">
      {#each all as l (l.id)}
        <button type="button" class="list" role="checkbox" aria-checked={mark(l)} onclick={() => toggle(l)}>
          <span class={['box', { on: mark(l) === 'true', some: mark(l) === 'mixed' }]}>
            {#if mark(l) === 'true'}<Icon name="check" size={1} />{/if}
          </span>
          <span class="t-label cut">{l.name}</span>
          <span class="t-small ink-2 num">{many(l.count, 'channel')}</span>
        </button>
      {/each}
    </div>
  {/if}
  <form onsubmit={create}>
    <Field
      bind:value={name}
      label={all.length && adding?.keys.length ? 'Or create a new list' : 'List name'}
      placeholder="Game night"
      maxlength={60}
      autofocus={!all.length || !adding?.keys.length}
    />
    <Button kind={all.length && adding?.keys.length ? 'plain' : 'primary'} type="submit" disabled={!name.trim()} {busy}>
      Create list
    </Button>
  </form>
</Sheet>
<Sheet
  bind:open={() => !!naming, (v) => !v && (lists.naming = undefined)}
  title="Rename list"
  size="s"
  settle={pending.settle}
>
  <form onsubmit={rename}>
    <Field bind:value={name} label="List name" maxlength={60} autofocus />
    <Button kind="primary" type="submit" disabled={!name.trim()}>Rename</Button>
  </form>
</Sheet>

<style>
  /* A long name is cut or wraps in the sheet's own width, and never widens it. */
  .all {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    margin: 0 calc(-1 * var(--s8)) var(--s16);
  }
  .list {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3rem;
    padding: 0 var(--s8);
    border-radius: var(--round);
  }
  .list > .cut {
    flex: 1;
  }
  .box {
    display: grid;
    place-items: center;
    width: 1.375rem;
    height: 1.375rem;
    border-radius: 6px;
    box-shadow: inset 0 0 0 1.5px var(--ink-3);
  }
  .some {
    box-shadow: inset 0 0 0 1.5px var(--ink-1);
    background: linear-gradient(var(--ink-1), var(--ink-1)) center / 0.625rem 0.125rem no-repeat;
  }
  .on {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  /* Large text on a phone: the count goes under the name, which is read whole. */
  @media (max-width: 18rem) {
    .list {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      column-gap: var(--s12);
      row-gap: 0;
      padding-block: var(--s4);
      text-align: left;
    }
    .list > .cut {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .list > .t-small {
      grid-column: 2;
    }
  }
  form {
    display: grid;
    gap: var(--s12);
  }
  form > :global(.button) {
    justify-self: start;
  }
  @media (hover: hover) {
    .list:hover {
      background: var(--glass-2);
    }
  }
</style>
