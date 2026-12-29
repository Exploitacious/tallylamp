<script lang="ts">
  import { marks, session, type Card } from '../api';
  import { Button, EmptyState, Icon, Pending, Poster, Sheet, Skeleton } from '../ui';
  import { setTaste, tasteData } from './say';

  /** "Choose titles you like": well-known titles of many kinds. A tap says "more" at once, a second tap takes it back. */
  interface Props {
    open: boolean;
    onclose?: () => void;
  }
  let { open = $bindable(), onclose }: Props = $props();
  const taste = tasteData();
  /** What is offered when it opens. Newer answers do not move the posters under a finger. */
  let offer = $state.raw<Card[]>();
  $effect.pre(() => {
    if (open && !offer?.length) offer = taste.data?.offer;
  });
  const liked = $derived(new Set(taste.data?.more.map((c) => c.key)));
  const on = (c: Card) => marks.taste({ key: c.key, taste: liked.has(c.key) ? 'more' : '' }) === 'more';
  const chosen = $derived(offer?.filter(on).length ?? 0);
  /** Done and Esc wait for the taps: one that the server refuses has to be seen here, where its tick goes back. */
  const pending = new Pending();
  async function done() {
    if (await pending.settle()) open = false;
  }
</script>

<Sheet bind:open title="Choose titles you like" size="l" {onclose} settle={pending.settle}>
  <p class="t-body ink-2">Select movies and shows you like. Home suggests more based on them and on what you watch.</p>
  {#if offer?.length}
    <ul data-nav="grid">
      {#each offer as c, i (c.key)}
        <li>
          <button
            type="button"
            aria-pressed={on(c)}
            data-autofocus={i === 0 ? '' : undefined}
            onclick={() => void pending.track(setTaste(c, on(c) ? '' : 'more', true))}
          >
            <span class="shot">
              <Poster card={c} width={160} />
              {#if on(c)}<span class="tick"><Icon name="check" size={1.25} /></span>{/if}
            </span>
            <span class="t-label cut">{c.title}</span>
            <span class="t-small ink-2 num cut">{[c.year, c.speech].filter(Boolean).join(', ')}</span>
          </button>
        </li>
      {/each}
    </ul>
  {:else if offer}
    {#if session.boot?.catalog.state === 'loading'}
      <EmptyState small title="No titles yet" say="Movies and shows are still loading." />
    {:else}
      <EmptyState small title="No titles to choose from" say="What you watch still shapes your recommendations." />
    {/if}
  {:else if taste.error}
    <EmptyState small title="Couldn't load titles" say={taste.error.message}>
      <Button kind="primary" onclick={() => void taste.refresh()}>Try again</Button>
    </EmptyState>
  {:else}
    <ul aria-busy="true">
      {#each { length: 12 } as _, i (i)}<li><Skeleton kind="tube" ratio="2 / 3" /></li>{/each}
    </ul>
  {/if}
  {#snippet actions()}
    <span class="count t-small ink-2 num" role="status">{chosen ? `${chosen} selected` : ''}</span>
    <Button kind="primary" onclick={() => void done()}>Done</Button>
  {/snippet}
</Sheet>

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(6.25rem, 1fr));
    gap: var(--s16) var(--s12);
    margin-top: var(--s16);
  }
  li {
    min-width: 0;
  }
  button {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    width: 100%;
    text-align: left;
    outline: none;
  }
  .shot {
    position: relative;
    display: block;
    margin-bottom: var(--s8);
    border-radius: var(--tube-s);
    corner-shape: squircle;
  }
  /* Chosen: a tick, which says it without color. No frame: that is what the focus looks like. */
  .tick {
    position: absolute;
    top: 0.5rem;
    left: 0.5rem;
    display: grid;
    place-items: center;
    width: 2rem;
    height: 2rem;
    border-radius: 50%;
    background: var(--ink-1);
    color: var(--on-ink);
    box-shadow: 0 0 0 2px var(--glass-0);
  }
  :global([data-remote]) button:focus {
    outline: none;
  }
  button:focus-visible .shot,
  :global([data-remote]) button:focus .shot {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: var(--focus-gap);
  }
  .count {
    align-self: center;
    margin-right: auto;
  }
</style>
