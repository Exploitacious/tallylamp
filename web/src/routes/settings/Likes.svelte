<script lang="ts">
  import { tick } from 'svelte';
  import { marks, notices, session, type Card } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { recover } from '../../lib/focus';
  import { listWords } from '../../lib/format/langs';
  import Picker from '../../lib/taste/Picker.svelte';
  import { setTaste, startOver, tasteData } from '../../lib/taste/say';
  import { Button, Chips, EmptyState, RowCard, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import { landing } from './landing';

  /** What the picks go by: what they watch most, the genres they leave out, and what they said about single titles. */
  const taste = tasteData();
  const t = $derived(taste.data);
  const without = $derived(session.prefs.without ?? []);
  const flip = (id: string) =>
    setPrefs({ without: without.includes(id) ? without.filter((g) => g !== id) : [...without, id] });
  const said = (list: Card[] | undefined, is: string) =>
    (list ?? []).filter((c) => marks.taste({ key: c.key, taste: c.taste ?? is }) === is);
  const lists = $derived([
    { id: 'more', title: 'More like this', cards: said(t?.more, 'more') },
    { id: 'less', title: 'Not for me', cards: said(t?.less, 'less') },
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
      notices.say('Your ratings are cleared.', { kind: 'good' });
      sure = false;
    }
    busy = false;
  }
</script>

{#if t}
  <section>
    <h2 class="t-head">Personalize Home</h2>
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
    <Item id="watched-genres" title="Genres you watch" read also={t.allGenres.length ? '' : 'without'}>
      <p class="t-body ink-2">
        {t.genres.length ? `${listWords(t.genres.map((g) => g.name))}.` : 'No viewing history yet.'}
      </p>
    </Item>
    {#if t.allGenres.length}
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
  <section data-setting="said" {@attach landing(lists.every((l) => !l.cards.length) ? 'said start-over' : 'said')}>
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
    {#if lists.every((l) => !l.cards.length)}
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
  <EmptyState small title="Couldn't load this page" say={taste.error.message}>
    <Button kind="primary" onclick={() => void taste.refresh()}>Try again</Button>
  </EmptyState>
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
</style>
