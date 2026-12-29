<script lang="ts">
  import { tick } from 'svelte';
  import { notices, session, type Card } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { recover } from '../../lib/focus';
  import { listWords } from '../../lib/format/langs';
  import Picker from '../../lib/taste/Picker.svelte';
  import { setTaste, startOver, tasteData } from '../../lib/taste/say';
  import { Button, Chips, RowCard, Skeleton } from '../../lib/ui';
  import { rated, shows } from './facts.svelte';
  import Item from './Item.svelte';
  import { landing } from './landing';
  import Unread from '../../lib/ui/Unread.svelte';

  /** What the picks go by: what they watch most, the genres they leave out, and what they said about single titles. */
  const taste = tasteData();
  const t = $derived(taste.data);
  const without = $derived(session.prefs.without ?? []);
  const flip = (id: string) =>
    setPrefs({ without: without.includes(id) ? without.filter((g) => g !== id) : [...without, id] });
  const lists = $derived([
    { id: 'more', title: 'More like this', cards: rated(t?.more ?? [], 'more') },
    { id: 'less', title: 'Not for me', cards: rated(t?.less ?? [], 'less') },
  ]);

  let picking = $state(false);
  let picked = $state(false);
  function back(c: Card) {
    setTaste(c, '');
    void tick().then(recover);
  }

  let sure = $state(false);
  let busy = $state(false);
  async function forget() {
    busy = true;
    if (await startOver(t!)) {
      notices.withdraw(['taste']); // what was said of one of them, with its Undo
      notices.say('Your ratings are cleared.', { kind: 'good' });
      sure = false;
    }
    busy = false;
  }
</script>

{#if t}
  <section>
    <h2 class="t-head">Personalize Home</h2>
    {#if shows('picker')}
      <Item
        id="picker"
        title="Choose titles you like"
        note="Your choices and what you watch decide which movies and shows Home recommends."
      >
        <div>
          <Button
            icon="thumb"
            aria-haspopup="dialog"
            onclick={() => {
              picked = true;
              picking = true;
            }}
          >
            Choose titles
          </Button>
        </div>
      </Item>
    {/if}
    <Item id="watched-genres" title="Genres you watch" read>
      <p class="t-body ink-2">
        {t.genres.length ? `${listWords(t.genres.map((g) => g.name))}.` : 'No viewing history yet.'}
      </p>
    </Item>
    {#if shows('without')}
      <Item
        id="without"
        title="Hide genres from recommendations"
        note="You can still find these titles in search and on genre pages."
      >
        <Chips
          label="Hide genres from recommendations"
          wrap
          value={without}
          chips={t.allGenres.map((g) => ({
            value: g.id,
            label: g.name,
            icon: without.includes(g.id) ? ('close' as const) : undefined,
          }))}
          onchange={flip}
        />
      </Item>
    {/if}
  </section>
  <section data-setting="said" {@attach landing('said')}>
    <h2 class="t-head">Your feedback</h2>
    {#each lists as l (l.id)}
      {#if l.cards.length}
        <Item id="said-{l.id}" title={l.title}>
          <ul data-nav="list">
            {#each l.cards as c (c.key)}
              <li>
                <RowCard card={c}>
                  {#snippet trailing()}
                    <Button size="s" kind="quiet" aria-label="Remove feedback for {c.title}" onclick={() => back(c)}>
                      Remove
                    </Button>
                  {/snippet}
                </RowCard>
              </li>
            {/each}
          </ul>
        </Item>
      {/if}
    {/each}
    {#if !shows('start-over')}
      <Item id="said-none" read>
        <p class="t-body ink-2">
          No ratings yet. Choose More like this or Not for me in the menu of a movie or show, or on its page.
        </p>
      </Item>
    {:else}
      <Item
        id="start-over"
        title="Reset feedback"
        note="Clears every More like this and Not for me. Your watch history stays."
      >
        <div class="do">
          {#if sure}
            <Button icon="trash" {busy} onclick={() => void forget()}>Clear ratings</Button>
            <Button kind="quiet" onclick={() => (sure = false)}>Cancel</Button>
          {:else}
            <Button onclick={() => (sure = true)}>Reset feedback</Button>
          {/if}
        </div>
      </Item>
    {/if}
  </section>
{:else if taste.error}
  <Unread why={taste.error.message} busy={taste.busy} again={() => taste.refresh()} />
{:else}
  <Skeleton w="60%" /><Skeleton w="40%" />
{/if}
{#if picked}<Picker bind:open={picking} />{/if}

<style>
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  ul {
    margin-inline: calc(-1 * var(--s8));
  }
  /* Large text on a phone: "Remove" goes under the title it is about. */
  @media (max-width: 18rem) {
    li > :global(.row) {
      flex-wrap: wrap;
      justify-content: flex-end;
    }
    li > :global(.row > .hit) {
      flex-basis: 8rem;
    }
  }
</style>
