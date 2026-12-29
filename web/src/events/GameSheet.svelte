<script lang="ts">
  import { data, session, type EventCard } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { around, clockTime, dayName, left, span, through } from '../lib/format/time';
  import { isLive, isOver, leagueOf, type Game } from '../lib/guide/board';
  import { cancelOf } from '../lib/guide/covers';
  import { games, playGame, spanOf } from '../lib/guide/games.svelte';
  import { recordingWords } from '../lib/record';
  import RecordMark from '../lib/RecordMark.svelte';
  import { Button, Icon, IconButton, Progress, Sheet, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  interface Props {
    open: boolean;
    game: Game | undefined;
    /** The games around it, for up and down once it plays. */
    among: readonly EventCard[];
  }
  let { open = $bindable(), game, among }: Props = $props();
  const e = $derived(game?.e);
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const live = $derived(!!e && isLive(e, now));
  const over = $derived(!!e && isOver(e, now));
  const told = $derived(!!e && games.reminded(e));
  const records = $derived(!!e && games.records(e));
  const planned = $derived(e && games.recordState(e));
  const parts = $derived(e ? games.partsSaid(e) : []);
  const made = $derived(e && games.recordingOf(e));
  /** What the button says of what a press takes away. */
  const cancels = $derived(e && made ? cancelOf(made, spanOf(e), h24) : undefined);
  const sides = $derived(e ? [e.away, e.home].filter((s) => !!s) : []);
  const library = data.library();
  $effect(() => {
    if (open) void library.warm(); // who is followed
  });
  const time = $derived.by(() => {
    if (!e) return '';
    if (!e.begins) return 'Time unknown';
    if (live) return `On now, started ${clockTime(e.begins, h24)}`;
    if (over) return 'Ended';
    const day = dayName(e.begins, now);
    const soon = e.begins - now < 90 * 60 ? `, ${around(e.begins, now, h24)}` : '';
    return `${day === 'Today' ? '' : `${day} `}${clockTime(e.begins, h24)}${soon}`;
  });
  function watch(source?: string) {
    if (!e) return;
    open = false;
    playGame(e, among, source);
  }
</script>

<Sheet bind:open title={e?.title ?? 'Game'} size="s">
  {#if e}
    <div class="all" data-hue={e.hue}>
      <div class="facts">
        <p class="t-label num when">
          {#if live}<span class="lamp"></span>{/if}{time}
        </p>
        <p class="t-label ink-2">
          {[leagueOf(e), game?.parts ? `${game.parts.length} events at once` : e.note].filter(Boolean).join(', ')}
        </p>
        <!-- The buttons say what a press does; what is already set is said here. -->
        {#if told || (planned && !parts.length)}<p class="t-label" role="status">
            {told ? `Reminder set${planned && !parts.length ? ', ' : ''}` : ''}{#if planned && !parts.length}<RecordMark
                state={planned}
                said
              />
              {recordingWords(planned)}{made?.until ? ` until ${clockTime(made.until, h24)}` : ''}{/if}
          </p>{/if}
        <!-- Only a stretch of it is booked: which one, and by what. -->
        {#if planned && parts.length}<p class="t-label" role="status">
            <RecordMark state={planned} said />
            {parts.join(' ')}
          </p>{/if}
      </div>
      {#if live && e.ends}
        <div class="bar">
          <Progress value={through(e.begins, e.ends, now)} hue />
          <span class="t-small ink-2 num">about {left(e.ends - now)}</span>
        </div>
      {/if}
      <div class="do" data-nav="grid">
        {#if live}
          {#if !game?.parts}<Button kind="primary" icon="play" data-autofocus onclick={() => watch()}>
              Watch
            </Button>{/if}
        {:else if e.begins > now}
          <Button
            kind={told ? 'plain' : 'primary'}
            icon={told ? 'bellOn' : 'bell'}
            pressed={told}
            data-autofocus
            onclick={() => games.remind(e, !told)}
          >
            {told ? 'Cancel reminder' : 'Remind me'}
          </Button>
        {/if}
        {#if !over && !game?.parts && session.features?.recording !== false}
          <Button
            icon="record"
            pressed={records}
            disabled={records && session.kid}
            note={records ? cancels?.note : undefined}
            onclick={() => void games.record(e, !records, made)}
          >
            {#if !records}Record{:else if cancels?.note}{cancels.label}{:else}{games.begun(e)
                ? 'Stop and delete'
                : 'Cancel recording'}{/if}
          </Button>
          <!-- Beside "Record": what keeps only a part of it goes by its own name. -->
          {#if !records && !session.kid}
            {#each games.partsOf(e) as part (part.id)}
              {const c = $derived(cancelOf(part, spanOf(e), h24))}
              <Button icon="close" note={c.note} onclick={() => void games.record(e, false, part)}>{c.label}</Button>
            {/each}
          {/if}
        {/if}
        {#if !live && !game?.parts}
          <Button icon="tv" note={over ? undefined : 'May show nothing until it starts'} onclick={() => watch()}>
            Try channel
          </Button>
        {/if}
      </div>
      {#if sides.some((s) => s.key)}
        <section>
          <h3 class="t-label ink-2">Follow a team to see its games first</h3>
          <!-- Until it is read nobody can say which of them is followed. -->
          {#if library.data}
            {#each sides as s (s.name)}
              {@render team(s)}
            {/each}
          {:else if library.error}
            <Unread
              title="Couldn't load the teams you follow"
              why={library.error.message}
              busy={library.busy}
              again={() => library.refresh()}
            />
          {:else}<Skeleton w="60%" />{/if}
        </section>
      {/if}
      {#if game?.parts}
        <section>
          <h3 class="t-label ink-2">Choose one to watch</h3>
          <div class="parts">
            {#each game.parts as x, i (x.key)}
              <Button size="s" onclick={() => ((open = false), playGame(x, among))}>
                {x.note || `Feed ${i + 1}`}
              </Button>
            {/each}
          </div>
        </section>
      {:else if e.feeds.length}
        <section>
          <h3 class="t-label ink-2">{e.feeds.length > 1 ? 'Feeds' : 'Channel'}</h3>
          {#each e.feeds as f (f.source)}
            <button type="button" class="line t-label" onclick={() => watch(f.source)}>
              <Icon name="play" size={1} /><span class="cut">{f.label}</span>
            </button>
          {/each}
        </section>
      {/if}
      {#if e.begins && e.ends && !live && !over}
        <p class="t-small ink-3 num">Runs about {span(e.ends - e.begins)}. Recordings continue 30 minutes longer.</p>
      {/if}
    </div>
  {/if}
</Sheet>

{#snippet team(s: { name: string; key?: string })}
  {const on = $derived(games.followed(s.key))}
  <div class="line t-label">
    <span class="cut">{s.name}</span>
    {#if s.key}<IconButton
        icon={on ? 'starOn' : 'star'}
        label={on ? `Stop following ${s.name}` : `Follow ${s.name}`}
        pressed={on}
        size="s"
        onclick={() => games.follow(s.key!, !on, s.name)}
      />{/if}
  </div>
{/snippet}

<style>
  .all {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  .facts {
    display: grid;
    gap: 0.125rem;
  }
  .when {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .lamp {
    width: 0.625rem;
    height: 0.625rem;
    border-radius: 50%;
    background: var(--lamp);
  }
  .bar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s12);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: stretch;
    gap: var(--s8);
  }
  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.375rem;
    margin-top: var(--s8);
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--s12);
    width: calc(100% + var(--s16));
    min-height: var(--control);
    margin: 0 calc(-1 * var(--s8));
    padding: 0 var(--s4) 0 var(--s8);
    border-radius: var(--round);
  }
  .line > .cut {
    flex: 1;
  }
  /* Large text on a phone: a team's name is read whole. */
  @media (max-width: 18rem) {
    .line > .cut {
      white-space: normal;
    }
  }
  @media (hover: hover) {
    button.line:hover {
      background: var(--glass-2);
    }
  }
</style>
