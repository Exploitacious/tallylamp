<script lang="ts">
  import { data, marks, type Scope } from '../lib/api';
  import { many } from '../lib/format/words';
  import { addList, renameList, setInList } from '../lib/guide/scopes.svelte';
  import { Button, Field, Icon, Pending, Sheet, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  interface Props {
    open: boolean;
    /** A channel to put in lists. Without one the sheet makes a list, or changes the name of `list`. */
    channel?: { key: string; name: string } | undefined;
    list?: Scope | undefined;
    onmade?: (list: Scope) => void;
  }
  let { open = $bindable(), channel, list, onmade }: Props = $props();

  const lists = $derived(open && channel ? data.lists() : undefined);
  const shown = $derived((lists?.data ?? []).filter((l) => !marks.gone(`list/${l.id}`)));
  let name = $state('');
  let busy = $state(false);
  let adding = $state(false);
  $effect(() => {
    if (!open) return;
    name = list?.name ?? '';
    adding = false;
  });
  const ask = $derived(!channel || adding || lists?.data?.length === 0);

  const has = (l: Scope) => !!channel && !!l.keys?.includes(channel.key);

  const pending = new Pending();
  async function save(e: SubmitEvent) {
    e.preventDefault();
    const to = name.trim();
    if (!to || busy) return;
    busy = true;
    await pending.track(send(to));
    busy = false;
  }
  async function send(to: string): Promise<boolean> {
    if (list) {
      // Left as it was, nothing is written: the list may have another name by now.
      const done = to === list.name || (await renameList(list.id, to));
      if (done) open = false;
      return done;
    }
    const made = await addList(to, channel ? [channel.key] : []);
    if (made && channel) {
      adding = false;
      name = '';
    } else if (made) {
      open = false;
      onmade?.(made);
    }
    return !!made;
  }
</script>

<Sheet
  bind:open
  title={channel ? `Channel lists with ${channel.name}` : list ? 'Rename list' : 'New channel list'}
  size="s"
  settle={pending.settle}
>
  {#if channel && shown.length}
    <div class="lists" data-nav="list">
      {#each shown as l (l.id)}
        <button
          type="button"
          class="list t-label"
          role="switch"
          aria-checked={has(l)}
          onclick={() => void pending.track(setInList(l, channel!.key, !has(l)))}
        >
          <span class="tick">
            {#if has(l)}<Icon name="check" size={1.25} />{/if}
          </span>
          <span class="cut">{l.name}</span>
          <span class="t-small ink-2 num">{many(l.count, 'channel')}</span>
        </button>
      {/each}
    </div>
  {:else if lists && !lists.data && lists.error}
    <Unread
      title="Couldn't load your channel lists"
      why={lists.error.message}
      busy={lists.busy}
      again={() => lists.refresh()}
    />
  {:else if lists && !lists.data}
    <Skeleton w="60%" />
  {/if}
  {#if ask}
    <form onsubmit={save}>
      <Field
        bind:value={name}
        label="List name"
        hint={channel ? undefined : list ? undefined : "Open a channel's menu and choose Add to list."}
        maxlength={60}
        data-autofocus
        enterkeyhint="done"
      />
      <Button kind="primary" type="submit" {busy} disabled={!name.trim()}>{list ? 'Save' : 'Create list'}</Button>
    </form>
  {:else if channel && lists?.data}
    <Button kind="quiet" icon="plus" onclick={() => (adding = true)}>New channel list</Button>
  {/if}
</Sheet>

<style>
  /* A long name is cut or wraps in the sheet's own width, and never widens it. */
  .lists {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    margin: 0 calc(-1 * var(--s8)) var(--s8);
  }
  .list {
    display: grid;
    grid-template-columns: 1.5rem minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s12);
    min-height: calc(var(--control) + 0.25rem);
    padding: 0 var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .tick {
    display: grid;
    place-items: center;
    width: 1.375rem;
    height: 1.375rem;
    border-radius: 5px;
    background: var(--glass-2);
  }
  .list[aria-checked='true'] .tick {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  /* Large text on a phone: the count goes under the name, which is read whole. */
  @media (max-width: 18rem) {
    .list {
      grid-template-columns: 1.5rem minmax(0, 1fr);
      padding-block: var(--s4);
    }
    .list > .cut {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .list > .t-small {
      grid-column: 2;
      text-align: left;
    }
  }
  form {
    display: grid;
    justify-items: start;
    gap: var(--s16);
  }
  form > :global(.field) {
    width: 100%;
  }
  @media (hover: hover) {
    .list:hover {
      background: var(--glass-2);
    }
  }
</style>
