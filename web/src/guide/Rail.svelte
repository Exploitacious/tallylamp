<script lang="ts">
  import { data, type Scope } from '../lib/api';
  import { count } from '../lib/format/words';
  import { scopeMenu } from '../lib/channels/scopeMenu';
  import { slice } from '../lib/guide/scopes.svelte';
  import { read } from '../lib/holds.svelte';
  import { contextMenu, Icon, Skeleton, type MenuItems } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  interface Props {
    value: string;
    onpick: (id: string) => void;
    /** A list of the person's own: a new one, or this one changed. */
    onlist: (list?: Scope) => void;
    ondrop: (list: Scope) => void;
  }
  let { value, onpick, onlist, ondrop }: Props = $props();

  const scopes = data.scopes();
  const parts = $derived(slice(scopes.data ?? []));
  let all = $state(false);
  // The group being looked at is never folded away.
  const groups = $derived(all || value.startsWith('group:'));

  const menuFor = (s: Scope) => (): MenuItems => {
    if (!s.id.startsWith('list:')) return scopeMenu(s);
    const moved = () =>
      read(scopes, (all) => (all.some((x) => x.id === s.id) ? undefined : `${s.name} was deleted meanwhile.`));
    const lines: MenuItems = [
      { label: 'Rename list', icon: 'edit', run: () => onlist(s) },
      { label: 'Delete list', icon: 'trash', run: () => ondrop(s) },
      null,
      ...scopeMenu(s),
    ];
    return lines.map((line) => line && { ...line, moved });
  };
</script>

{#snippet one(s: Scope)}
  <button
    type="button"
    class="scope t-label"
    data-hue={s.hue}
    data-fk="scope:{s.id}"
    aria-current={s.id === value ? 'true' : undefined}
    onclick={() => onpick(s.id)}
    {@attach contextMenu(menuFor(s), () => s.name)}
  >
    {#if s.id === 'fav'}<Icon name="starOn" size={1} />{:else if s.hue && s.hue !== 'general'}<span class="bar"
      ></span>{:else if s.kind === 'genre'}<span class="bar plain"></span>{/if}
    <span class="name">{s.name}</span>
    {#if s.lock}<Icon name="lock" size={0.875} />{/if}
    <span class="n t-small num">{count(s.count)}</span>
  </button>
{/snippet}

<nav class="rail" aria-label="Channels" data-nav="list" data-enter="current">
  {#if scopes.data}
    {#each parts.mine as s (s.id)}{@render one(s)}{/each}
    {#each parts.lists as s (s.id)}{@render one(s)}{/each}
    <button type="button" class="scope new t-label" onclick={() => onlist()}>
      <Icon name="plus" size={1} /><span class="name">New channel list</span>
    </button>
    <hr />
    {#each parts.kinds as s (s.id)}{@render one(s)}{/each}
    {#if parts.countries.length}
      <hr />
      {#each parts.countries as s (s.id)}{@render one(s)}{/each}
    {/if}
    {#if parts.groups.length}
      <hr />
      <button type="button" class="scope t-label" aria-expanded={groups} onclick={() => (all = !groups)}>
        <Icon name={groups ? 'down' : 'right'} size={1} />
        <span class="name">All provider groups</span>
        <span class="n t-small num">{parts.groups.length}</span>
      </button>
      {#if groups}{#each parts.groups as s (s.id)}{@render one(s)}{/each}{/if}
    {/if}
  {:else if scopes.error}
    <Unread
      title="Couldn't load your lists"
      why={scopes.error.message}
      busy={scopes.busy}
      again={() => scopes.refresh()}
    />
  {:else}
    {#each [0, 1, 2, 3, 4, 5, 6, 7, 8, 9] as i (i)}<span class="wait"><Skeleton w="{5 + ((i * 3) % 5)}rem" /></span>
    {/each}
  {/if}
</nav>

<style>
  .rail {
    display: flex;
    flex-direction: column;
    gap: 1px;
    height: 100%;
    padding: 0 var(--s8) var(--s16) calc(var(--gutter) - var(--s12));
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
  }
  .scope {
    display: flex;
    align-items: center;
    flex: none;
    gap: 0.5rem;
    min-height: calc(var(--control) - 0.375rem);
    padding: var(--s4) var(--s8) var(--s4) var(--s12);
    border-radius: var(--round);
    color: var(--ink-2);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  /* A name takes the lines it needs: of a provider's groups only the last word may tell two apart. */
  .name {
    min-width: 0;
    overflow-wrap: break-word;
    text-align: left;
  }
  .scope > :global(svg) {
    flex: none;
    margin-left: -0.25rem;
  }
  .scope[aria-current] {
    background: var(--glass-3);
    color: var(--ink-1);
  }
  .bar {
    flex: none;
    width: 0.3125rem;
    height: 0.875rem;
    border-radius: 1px;
    background: var(--mark);
  }
  .plain {
    background: var(--glass-4);
  }
  .n {
    margin-left: auto;
    color: var(--ink-3);
  }
  .scope[aria-current] .n {
    color: var(--ink-2);
  }
  .new {
    color: var(--ink-3);
  }
  hr {
    flex: none;
    width: calc(100% - var(--s12) - var(--s8));
    height: 1px;
    margin: var(--s8) var(--s8) var(--s8) var(--s12);
    border: 0;
    background: var(--line-1);
  }
  .wait {
    padding: 0.5rem var(--s12);
  }
  @media (hover: hover) {
    .scope:not([aria-current]):hover {
      background: var(--glass-2);
      color: var(--ink-1);
    }
  }
</style>
