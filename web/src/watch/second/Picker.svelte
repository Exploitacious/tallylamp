<script lang="ts">
  import { untrack } from 'svelte';
  import { session, type Card, type Row } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { hourOf } from '../../lib/format/words';
  import { later } from '../../lib/api/later';
  import { player } from '../../lib/player';
  import { Sheet, Skeleton } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { stage } from '../stage.svelte';
  import { second } from './second.svelte';

  /** What can stand beside what plays. The house only offers what it would not refuse. */
  let rows = $state.raw<Row[]>();
  let full = $state('');
  let unread = $state('');
  let asked = 0;

  function ask() {
    const id = player.session?.id;
    if (!id) return;
    const n = ++asked;
    rows = undefined;
    full = unread = '';
    later.beside(id).then(
      (b) => {
        if (n !== asked) return;
        rows = b.rows;
        full = b.full ?? '';
      },
      (err: Error) => n === asked && (unread = err.message),
    );
  }
  $effect(() => {
    if (stage.panel === 'second') untrack(ask);
  });

  function pick(card: Card) {
    second.show(card, card.play ?? { key: card.key });
    stage.panel = '';
  }
</script>

<Sheet bind:open={() => stage.panel === 'second', (v) => v || (stage.panel = '')} title="Second video" over>
  {#if unread}
    <Unread title="Couldn't load what can stand beside it" why={unread} again={ask} />
  {:else if !rows}
    <Skeleton w="70%" /><Skeleton w="55%" />
  {:else if full}
    <p class="t-body">{full}</p>
  {:else if rows.length === 0}
    <p class="t-body">
      Nothing else is available right now. You can add a recording, a video saved on the server, or what someone else is
      watching.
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
                {#if card.sub || card.on}<span class="t-small ink-2">
                    {hourOf(card, clock.minute, session.prefs.clock24) ?? card.on?.title ?? card.sub}
                  </span>{/if}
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
