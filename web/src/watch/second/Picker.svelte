<script lang="ts">
  import { untrack } from 'svelte';
  import { notices, type Card, type Row } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { player } from '../../lib/player';
  import { Sheet, Skeleton } from '../../lib/ui';
  import { stage } from '../stage.svelte';
  import { second } from './second.svelte';

  /** What can stand beside what plays. The house only offers what it would not refuse. */
  let rows = $state.raw<Row[]>();
  let full = $state('');
  let asked = 0;

  $effect(() => {
    if (stage.panel !== 'second') return;
    const id = untrack(() => player.session?.id);
    if (!id) return;
    const n = ++asked;
    rows = undefined;
    full = '';
    later.beside(id).then(
      (b) => {
        if (n !== asked) return;
        rows = b.rows;
        full = b.full ?? '';
      },
      (err: unknown) => {
        notices.fail(err);
        stage.panel = '';
      },
    );
  });

  function pick(card: Card) {
    second.show(card, card.play ?? { key: card.key });
    stage.panel = '';
  }
</script>

<Sheet bind:open={() => stage.panel === 'second', (v) => v || (stage.panel = '')} title="Second picture" over>
  {#if !rows}
    <Skeleton w="70%" /><Skeleton w="55%" />
  {:else if full}
    <p class="t-body">{full}</p>
  {:else if rows.length === 0}
    <p class="t-body">
      Nothing else is in the house right now. A recording, a movie that has come in, or what somebody else is watching
      can stand beside this.
    </p>
  {:else}
    {#each rows as row (row.id)}
      <section>
        <h3 class="t-label ink-2">{row.title}</h3>
        <ul>
          {#each row.cards as card (card.key)}
            <li>
              <button type="button" onclick={() => pick(card)}>
                <span class="t-body">{card.title}</span>
                {#if card.sub || card.on}<span class="t-small ink-2">{card.on?.title ?? card.sub}</span>{/if}
              </button>
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
</Sheet>

<style>
  section {
    display: grid;
    gap: var(--s4);
    margin-bottom: var(--s16);
  }
  button {
    display: grid;
    width: 100%;
    min-height: var(--control);
    align-content: center;
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
    text-align: left;
  }
  button:hover {
    background: var(--glass-2);
  }
</style>
