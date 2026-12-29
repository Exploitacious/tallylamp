<script lang="ts">
  import { session } from '../api';
  import { count } from '../format/words';
  import { Field, Icon, rem, Skeleton, VirtualRows } from '../ui';
  import Unread from '../ui/Unread.svelte';
  import { houseSettings as house } from './settings.svelte';

  /** The cities found in the names of the local channels. Choosing one puts its stations into the lineup. */
  interface Props {
    value: string;
    onchange: (city: string) => void;
  }
  let { value, onchange }: Props = $props();
  let q = $state('');
  const all = $derived(house.now?.markets ?? []);
  const words = $derived(q.trim().toLowerCase());
  const list = $derived(words ? all.filter((m) => m.name.toLowerCase().includes(words)) : all);
  const loading = $derived(session.boot?.catalog.state !== 'ready' && !all.length);
  // Where the count stands under the city (below), a row holds two lines and air, so that it reads with its own city.
  const narrow = matchMedia('(max-width: 18rem)');
  let two = $state(narrow.matches);
  $effect(() => {
    void rem();
    const read = () => (two = narrow.matches);
    read();
    narrow.addEventListener('change', read);
    return () => narrow.removeEventListener('change', read);
  });
  // The names come with the channels: look again until they do.
  $effect(() => {
    if (!loading) return;
    const t = setInterval(() => void house.answer.refresh(), 2500);
    return () => clearInterval(t);
  });
</script>

{#if all.length}
  <div class="city">
    <Field bind:value={q} label="Your city" quiet icon="search" placeholder="City or state" clear />
    <div class="list" role="radiogroup" aria-label="Your city">
      {#if list.length}
        <VirtualRows
          total={list.length}
          get={(i) => list[i]}
          height={two ? 3.5 : 2.75}
          at={Math.max(
            0,
            list.findIndex((m) => m.name === value),
          )}
          label="Cities"
          name="cities"
        >
          {#snippet row(m, x)}
            {#if m}
              <button
                type="button"
                class={['t-label', { on: m.name === value }]}
                role="radio"
                aria-checked={m.name === value}
                tabindex={x.tabindex}
                data-item
                onclick={() => onchange(m.name)}
              >
                <span class="tick">
                  {#if m.name === value}<Icon name="check" size={1.125} />{/if}
                </span>
                <span class="cut name">{m.name}</span>
                <span class="t-small ink-2 num">{count(m.count)} {m.count === 1 ? 'station' : 'stations'}</span>
              </button>
            {/if}
          {/snippet}
        </VirtualRows>
      {:else}
        <p class="t-body ink-2 none">No local stations there. Try the nearest large city.</p>
      {/if}
    </div>
  </div>
{:else if !house.now && house.answer.error}
  <Unread
    title="Couldn't load the cities"
    why={house.answer.error.message}
    busy={house.answer.busy}
    again={() => house.answer.refresh()}
  />
{:else if !house.now}
  <Skeleton w="60%" />
{:else if loading}
  <p class="t-body ink-2" role="status">Channels are still loading. Their cities will appear here.</p>
{:else}
  <p class="t-body ink-2">Your provider has no local stations in the selected countries.</p>
{/if}

<style>
  .city {
    display: grid;
    gap: var(--s8);
  }
  .list {
    height: 19rem;
    overflow: auto;
    overscroll-behavior: contain;
    border-radius: var(--round);
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-1);
  }
  button {
    display: flex;
    align-items: center;
    gap: var(--s12);
    width: 100%;
    height: 100%;
    padding: 0 var(--s16) 0 var(--s12);
    outline-offset: calc(-1 * var(--focus)) !important;
    border-radius: var(--round);
  }
  .on {
    background: var(--glass-3);
  }
  .tick {
    width: 1.125rem;
  }
  .name {
    flex: 1;
  }
  .none {
    padding: var(--s16);
  }
  /* Large text on a phone: the count goes under the city, which has the width to itself. */
  @media (max-width: 18rem) {
    button {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-content: center;
      gap: 0 var(--s8);
      padding-inline: var(--s8);
    }
    .tick:empty {
      width: 0;
    }
    button > .t-small {
      grid-column: 2;
      text-align: left;
    }
  }
  @media (hover: hover) {
    button:not(.on):hover {
      background: var(--glass-2);
    }
  }
</style>
