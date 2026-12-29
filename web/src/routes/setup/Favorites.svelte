<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError, data, events, marks, session, type GuideChannel } from '../../lib/api';
  import { Button, Field, Icon, Plate, Skeleton } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';

  /** Step 4: a wall of channel plates to put stars on, while the rest of the lists comes in. */
  interface Props {
    ondone: (picked: number) => void;
  }
  let { ondone }: Props = $props();
  const MOST = 10;
  let q = $state('');
  let list = $state.raw<GuideChannel[]>();
  let problem = $state<string>();
  let picked = $state<string[]>([]);
  const ready = $derived((session.boot?.catalog.channels ?? 0) > 0);
  // The lineup is made again after the city and the countries were chosen: ask again when it is there.
  let made = $state(0);
  onMount(() => events.on('catalog', () => made++));

  $effect(() => {
    if (!ready) return;
    void made;
    const stop = new AbortController();
    const words = q.trim();
    const wait = setTimeout(
      async () => {
        try {
          const w = await api.guide(
            { scope: 'mine', limit: 96, hours: 1, ...(words ? { q: words } : {}) },
            { signal: stop.signal },
          );
          list = w.channels;
          problem = undefined;
          if (!words) for (const c of w.channels) if (c.fav && !picked.includes(c.key)) picked = [...picked, c.key];
        } catch (err) {
          if (err instanceof ApiError) problem = err.message;
          else if (!stop.signal.aborted) throw err;
        }
      },
      words ? 120 : 0,
    );
    return () => {
      clearTimeout(wait);
      stop.abort();
    };
  });
  function flip(c: GuideChannel) {
    const on = !picked.includes(c.key);
    if (on && picked.length >= MOST) return;
    picked = on ? [...picked, c.key] : picked.filter((k) => k !== c.key);
    marks.setFavorite(c.key, on);
  }
  async function done() {
    await data.home().refresh();
    ondone(picked.length);
  }
</script>

<div class="top">
  <p class="t-body ink-2 num" role="status">
    {picked.length === 0
      ? 'Pick the channels you watch most. They appear first on Home and in the guide.'
      : picked.length < MOST
        ? `${picked.length} selected. Choose up to 10 now, and more later.`
        : "10 selected. You can add more later with a channel's star."}
  </p>
  {#if ready}<Field bind:value={q} label="Find a channel" quiet icon="search" placeholder="Find a channel" clear />{/if}
</div>
{#if problem && !list}
  <Unread title="Couldn't load the channels" why={problem} again={() => made++} />
{:else if list}
  <div class="wall" data-nav="grid" role="group" aria-label="Channels">
    {#each list as c (c.key)}
      <button
        type="button"
        class={{ on: picked.includes(c.key) }}
        aria-pressed={picked.includes(c.key)}
        disabled={picked.length >= MOST && !picked.includes(c.key)}
        onclick={() => flip(c)}
      >
        <Plate name={c.name} logo={c.logo} plate={c.plate} hue={c.hue} width={6.5} />
        <span class="t-small cut">{c.name}</span>
        <span class="star"><Icon name={picked.includes(c.key) ? 'starOn' : 'star'} size={1.125} /></span>
      </button>
    {:else}
      <p class="t-body ink-2">No matching channels</p>
    {/each}
  </div>
{:else}
  <div class="wall" aria-busy="true">
    {#each { length: 18 } as _, i (i)}<Skeleton kind="tube" w="6.5rem" ratio="16 / 10" />{/each}
  </div>
  <p class="t-body ink-2" role="status">Loading channels…</p>
{/if}
<div class="do">
  <Button kind="primary" size="l" data-autofocus onclick={() => void done()}>
    {picked.length ? 'Start watching' : 'Skip favorites'}
  </Button>
</div>

<style>
  .top {
    display: grid;
    gap: var(--s16);
    margin-bottom: var(--s16);
  }
  .top > :global(.field) {
    max-width: 22rem;
  }
  .wall {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(6.5rem, 1fr));
    gap: var(--s16) var(--s12);
    max-height: 30rem;
    margin: 0 calc(-1 * var(--s8));
    padding: var(--s8);
    overflow: auto;
    overscroll-behavior: contain;
  }
  button {
    position: relative;
    display: grid;
    justify-items: start;
    gap: 0.375rem;
    min-width: 0;
    border-radius: var(--tube-s);
    corner-shape: squircle;
  }
  button > .cut {
    width: 6.5rem;
  }
  button:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .star {
    position: absolute;
    top: 0.25rem;
    left: 5rem;
    display: grid;
    place-items: center;
    width: 1.375rem;
    height: 1.375rem;
    border-radius: 6px;
    background: var(--over);
    color: var(--over-ink);
    opacity: 0;
  }
  button:hover .star,
  .on .star {
    opacity: 1;
  }
  .on :global(.plate) {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: 2px;
  }
  .do {
    margin-top: var(--s16);
  }
</style>
