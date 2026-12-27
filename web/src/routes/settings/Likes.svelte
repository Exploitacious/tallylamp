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
    { id: 'more', title: 'More like these', cards: said(t?.more, 'more') },
    { id: 'less', title: 'Not for you', cards: said(t?.less, 'less') },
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
      notices.say('Everything you said is forgotten.', { kind: 'good' });
      sure = false;
    }
    busy = false;
  }
</script>

{#if t}
  <section>
    <h2 class="t-head">Picks</h2>
    <Item id="picker" title="What do you like?" note="Tap a few titles. Home picks by them, and by what you watch.">
      <div>
        <Button
          icon="thumb"
          aria-haspopup="dialog"
          onclick={() => {
            picked = true;
            picking = true;
          }}
        >
          Choose some
        </Button>
      </div>
    </Item>
    <Item id="watched-genres" title="What the picks go by" read also={t.allGenres.length ? '' : 'without'}>
      <p class="t-body ink-2">
        {t.genres.length ? `${listWords(t.genres.map((g) => g.name))}.` : 'Nothing to go by yet.'}
      </p>
    </Item>
    {#if t.allGenres.length}
      <Item
        id="without"
        title="Genres to leave out"
        note="Shelves and picks skip them. Search and a genre's own page still have them."
      >
        <Chips
          label="Genres to leave out"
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
    <h2 class="t-head">What you said</h2>
    {#each lists as l (l.id)}
      {#if l.cards.length}
        <Item id="said-{l.id}" title={l.title}>
          <ul data-nav="list">
            {#each l.cards as c (c.key)}
              <li>
                <RowCard card={c}>
                  {#snippet trailing()}
                    <Button size="s" kind="quiet" aria-label="Take back {c.title}" onclick={() => back(c)}>
                      Take back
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
          Nothing yet. “More like this” and “Not for me” are in the menu of a movie or show, and on its page.
        </p>
      </Item>
    {:else}
      <Item id="start-over" title="Start over" note="Forgets every “More like this” and “Not for me”.">
        <div class="do">
          {#if sure}
            <Button icon="trash" {busy} onclick={() => void forget()}>Yes, forget them</Button>
            <Button kind="quiet" onclick={() => (sure = false)}>Keep them</Button>
          {:else}
            <Button onclick={() => (sure = true)}>Start over</Button>
          {/if}
        </div>
      </Item>
    {/if}
  </section>
{:else if taste.error}
  <EmptyState small title="This page didn't load" say={taste.error.message}>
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
