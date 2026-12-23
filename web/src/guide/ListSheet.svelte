<script lang="ts">
  import { data, type Scope } from '../lib/api';
  import { many } from '../lib/format/words';
  import { addList, renameList, setInList } from '../lib/guide/scopes.svelte';
  import { Button, EmptyState, Field, Icon, Sheet } from '../lib/ui';

  interface Props {
    open: boolean;
    /** A channel to put in lists. Without one the sheet makes a list, or changes the name of `list`. */
    channel?: { key: string; name: string } | undefined;
    list?: Scope | undefined;
    onmade?: (list: Scope) => void;
  }
  let { open = $bindable(), channel, list, onmade }: Props = $props();

  const lists = $derived(open && channel ? data.lists() : undefined);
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

  async function save(e: SubmitEvent) {
    e.preventDefault();
    const to = name.trim();
    if (!to || busy) return;
    busy = true;
    if (list) {
      await renameList(list.id, to);
      open = false;
    } else {
      const made = await addList(to, channel ? [channel.key] : []);
      if (made && channel) {
        adding = false;
        name = '';
      } else if (made) {
        open = false;
        onmade?.(made);
      }
    }
    busy = false;
  }
</script>

<Sheet bind:open title={channel ? `Lists with ${channel.name}` : list ? 'Change the name' : 'A new list'} size="s">
  {#if channel && lists?.data?.length}
    <div class="lists" data-nav="list">
      {#each lists.data as l (l.id)}
        <button
          type="button"
          class="list t-label"
          role="switch"
          aria-checked={has(l)}
          onclick={() => void setInList(l, channel!.key, !has(l))}
        >
          <span class="tick">
            {#if has(l)}<Icon name="check" size={1.25} />{/if}
          </span>
          <span class="cut">{l.name}</span>
          <span class="t-small ink-2 num">{many(l.count, 'channel')}</span>
        </button>
      {/each}
    </div>
  {:else if channel && lists?.error && !lists.data}
    <EmptyState small title="Your lists didn't load" say={lists.error.message}>
      <Button onclick={() => void lists.refresh()}>Try again</Button>
    </EmptyState>
  {/if}
  {#if ask}
    <form onsubmit={save}>
      <Field
        bind:value={name}
        label="Name of the list"
        hint={channel ? undefined : list ? undefined : 'Add channels to it from the menu of any channel.'}
        maxlength={60}
        data-autofocus
        enterkeyhint="done"
      />
      <Button kind="primary" type="submit" {busy} disabled={!name.trim()}>{list ? 'Save' : 'Make the list'}</Button>
    </form>
  {:else if channel && lists?.data}
    <Button kind="quiet" icon="plus" onclick={() => (adding = true)}>New list</Button>
  {/if}
</Sheet>

<style>
  .lists {
    display: grid;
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
