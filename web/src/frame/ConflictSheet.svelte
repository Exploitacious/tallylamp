<script lang="ts">
  import { untrack } from 'svelte';
  import { house, session, type Conflict, type ConflictOption, type Line } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { around } from '../lib/format/time';
  import { focusFirst } from '../lib/focus';
  import { player } from '../lib/player';
  import { Button, Lamp, Plate, Poster, Sheet } from '../lib/ui';
  import FreeNow from './FreeNow.svelte';
  import { upNext } from '../watch/upnext.svelte';

  // The question of who gets the line. Every word in it was written by the server.
  let shown = $state.raw<Conflict>();
  let open = $state(false);
  let answered = false;
  /** What would end the picture of somebody who cannot be asked takes a second press, which says so. */
  let sure = $state.raw<{ option: ConflictOption; at: number }>();
  /** What stopping costs, when that is more than what its button says already. */
  const costs = (o: ConflictOption | undefined) =>
    o?.note && o.confirm !== `${o.note.replace(/^Stops/, 'Stop')} now` ? o.note : undefined;
  let ways = $state<HTMLElement>();
  // The button that was pressed is gone: a remote needs to stand somewhere.
  $effect(() => {
    void sure;
    if (ways && untrack(() => open)) focusFirst(ways);
  });
  function press(o: ConflictOption, at: number) {
    if (o.confirm && !sure) {
      sure = { option: o, at };
      return;
    }
    answered = o.id !== 'ask';
    player.choose(o);
  }
  $effect(() => {
    if (player.conflict) {
      shown = player.conflict;
      answered = false;
      sure = undefined;
      open = true;
    } else open = false;
  });
  /**
   * Whoever the question is about has let go, or somebody has joined them, so what it offers is no longer so. What was asked
   * for is asked for again, and the server plays it, or asks in the words of now. Once for each thing the line says: an
   * answer that is ahead of the line then stands.
   */
  let about: Line | undefined;
  $effect(() => {
    const line = house.line;
    const was = player.conflict?.holder;
    if (!was?.holder || line === about || line.state === 'unknown' || player.asking !== undefined) return;
    if (line.holder === was.holder && line.stops === was.stops) return;
    about = line;
    untrack(() => player.target && void player.play(player.target, { card: player.card, how: 'card' }));
  });
  const card = $derived(shown?.holder.card);
  /** What is on already leads the choices when it can be joined: it is not said twice. */
  const free = $derived(
    (shown?.free ?? []).filter((c) => !(c.key === card?.key && shown?.options.some((o) => o.id === 'join'))),
  );
  const live = $derived(card?.kind === 'channel' || card?.kind === 'event');
  /** A recording says what it records in the title already; a sheet about time is not about who started when. */
  const since = $derived(
    shown?.holder.since && !shown.holder.until ? around(shown.holder.since, clock.minute, session.prefs.clock24) : '',
  );

  // While somebody is being asked the sheet stays, with the time they have.
  let left = $state(0);
  $effect(() => {
    const until = player.asking;
    if (until === undefined) return;
    const read = () => (left = Math.max(0, Math.ceil((until - performance.now()) / 1000)));
    read();
    const t = setInterval(read, 250);
    return () => clearInterval(t);
  });
  const asked = $derived(shown?.holder.viewers?.find((v) => !v.external));
  /** Nobody knows who sits in front of the TV that always comes first. */
  const who = $derived((asked?.first ? asked.where : asked?.name) || 'them');

  function closed() {
    if (answered || !player.conflict) return;
    // Asked because the next episode was to begin: left alone, it does not ask again every ten seconds.
    const next = player.target?.key === player.next?.key;
    player.dismissConflict(); // with nothing left to play the player page leaves by itself
    if (next) upNext.refuse();
  }
</script>

{#snippet stop()}
  <Button wide size="l" note={costs(sure?.option)} onclick={() => sure && press(sure.option, 0)}>
    {sure?.option.confirm}
  </Button>
{/snippet}

<Sheet bind:open title={shown?.title ?? ''} onclose={closed}>
  {#if shown}
    <div class="stack">
      {#if card || shown.body}
        <div class="top">
          {#if card}
            <span class={['art', { tall: !live }]}>
              {#if live}<Plate
                  name={card.title}
                  logo={card.logo}
                  plate={card.plate}
                  hue={card.hue}
                  width={5.5}
                />{:else}<Poster {card} width={64} />{/if}
            </span>
          {/if}
          <div>
            {#if card}<p class="t-label cut-2">
                {shown.holder.recording?.card.title ?? card.on?.title ?? card.title}
              </p>{/if}
            {#if card?.kind === 'episode' && card.sub}<p class="t-small ink-2 cut num">{card.sub}</p>{/if}
            {#if since}<p class="t-small ink-2 num">{since}</p>{/if}
            {#if shown.body}<p class="t-body ink-2">{shown.body}</p>{/if}
          </div>
        </div>
      {/if}
      {#if player.asking !== undefined}
        <div class="asking" role="status">
          <p class="t-label num">
            <Lamp state="asking" size={0.75} />Asking {who}. {left ? `${left} seconds to answer` : 'One moment'}
          </p>
          <span class="time"><i style:transform="scaleX({left / 20})"></i></span>
          <Button wide onclick={() => (open = false)}>Cancel</Button>
        </div>
      {:else}
        <div class="do" data-nav="list" bind:this={ways}>
          {#each shown.options as o, i (o.id)}
            {#if !sure}
              <Button
                wide
                size="l"
                kind={o.primary ? 'primary' : 'plain'}
                note={o.note}
                data-autofocus={o.primary ? '' : undefined}
                onclick={() => press(o, i)}
              >
                {o.label}
              </Button>
            {:else if i === sure.at}
              <!-- In the place of what was pressed, so a second tap by accident leaves it on. -->
              <Button wide size="l" kind="primary" data-autofocus="" onclick={() => (sure = undefined)}>Cancel</Button>
            {:else if i === (sure.at || 2) - 1}
              {@render stop()}
            {:else}
              <span class="room"><Button wide size="l" note={o.note} disabled>{o.label}</Button></span>
            {/if}
          {/each}
          {#if sure && shown.options.length === 1}{@render stop()}{/if}
        </div>
      {/if}
      {#if free.length}
        <div class="free">
          <FreeNow title="Available without interrupting anyone" cards={free} onplay={() => (answered = true)} />
        </div>
      {/if}
    </div>
  {/if}
</Sheet>

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
  }
  .top {
    display: flex;
    align-items: center;
    gap: var(--s16);
  }
  .top > div {
    display: grid;
    gap: 0.25rem;
    min-width: 0;
  }
  .art {
    flex: none;
    width: 5.5rem;
  }
  .art.tall {
    width: 4rem;
  }
  /* Everything keeps its place between the two presses. */
  .room {
    visibility: hidden;
  }
  .do,
  .asking {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s8);
  }
  .asking p {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  .time {
    height: 0.1875rem;
    margin-bottom: var(--s8);
    background: var(--line-2);
    overflow: hidden;
  }
  .time i {
    display: block;
    height: 100%;
    background: var(--ink-1);
    transform-origin: left;
    transition: transform 1s linear;
  }
  .free {
    --gutter: var(--s24);
    min-width: 0;
  }
  /* A phone's sheet has less at its sides: a row that reaches further made the sheet go sideways. */
  :global(.sheet.phone) .free {
    --gutter: var(--s16);
  }
  /* Large text on a narrow phone: the picture would leave the words beside it a few letters each. */
  @media (max-width: 19rem) {
    .art {
      display: none;
    }
  }
</style>
