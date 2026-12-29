<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { data, session, type EventCard } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { focusFirst } from '../lib/focus';
  import { atClock } from '../lib/format/before';
  import { around } from '../lib/format/time';
  import { columnsOf, fit, isLive, type Game, type When } from '../lib/guide/board';
  import { gameMenu, games, playGame } from '../lib/guide/games.svelte';
  import { look } from '../lib/look.svelte';
  import { Button, Chips, EmptyState, EventTile, Field, Icon, IconButton, rem, Shelf, Skeleton, Tabs } from '../lib/ui';
  import { router } from '../router';
  import Board from '../events/Board.svelte';
  import GameSheet from '../events/GameSheet.svelte';

  const WHENS: When[] = ['now', 'today', 'week', 'undated'];
  const SPAN: Record<When, string> = { now: 'right now', today: 'today', week: 'this week', undated: 'without a time' };
  const asked = $derived(router.match?.params.when as When | undefined);
  const when = $derived<When>(asked && WHENS.includes(asked) ? asked : 'today');
  const sport = $derived(router.match?.query.get('sport') ?? '');
  let words = $state(router.match?.query.get('q') ?? '');
  let q = $state(router.match?.query.get('q') ?? '');
  $effect(() => {
    const next = words.trim();
    if (next === q) return;
    const wait = setTimeout(() => {
      q = next;
      router.query({ q: next || undefined });
    }, 100);
    return () => clearTimeout(wait);
  });
  const now = $derived(clock.minute);
  const answer = $derived(data.events({ when, q: q || undefined }));
  const given = $derived(answer.data);
  /** The answer before the filter by sport, so the chips and the board change in the same moment. */
  const all = $derived((given?.events ?? []).filter((e) => when === 'undated' || !e.ends || e.ends > now));
  const slug = (s: string) => s.toLowerCase().replace(/[^a-z0-9]+/g, '-');
  const events = $derived(sport ? all.filter((e) => slug(e.sport ?? 'other') === slug(sport)) : all);
  const names = $derived(new Map(given?.sports.map((s) => [slug(s.id), s.name])));
  const sportName = (id: string) => names.get(slug(id)) ?? id.charAt(0).toUpperCase() + id.slice(1);

  const counts = $derived(given?.counts);
  const tabs = $derived([
    { value: 'now' as const, label: 'On now', count: counts?.now },
    { value: 'today' as const, label: 'Today', count: counts?.today },
    { value: 'week' as const, label: 'This week', count: counts?.week },
    { value: 'undated' as const, label: 'Time unknown', count: counts?.undated },
  ]);
  /** This week holds every other day: with nothing in it there is nowhere else to send somebody. */
  const inWeek = $derived(when !== 'week' && !!counts?.week);
  const chips = $derived([
    { value: '', label: 'All' },
    ...(given?.sports ?? []).map((s) => ({ value: s.id, label: s.name, count: s.count })),
  ]);

  // Columns as wide as a team's name needs, as many as there is room for. A name has two lines: with long ones among
  // those shown a column is wider, and there are fewer of them.
  const long = $derived(events.some((e) => Math.max(e.home?.name.length ?? 0, e.away?.name.length ?? 0) > 24));
  let px = $state(0);
  const width = $derived(px / rem());
  onMount(() => {
    const el = document.querySelector('main');
    if (!el) return;
    const watch = new ResizeObserver(() => (px = el.clientWidth));
    watch.observe(el);
    return () => watch.disconnect();
  });
  const least = $derived(look.tv ? (long ? 20 : 17) : long ? 16 : 15); // rem
  const most = $derived(Math.max(1, Math.floor((width - 3) / least)));
  const wide = $derived(most >= 2);
  const fresh = $derived(when === 'undated' ? events.filter((e) => !e.stale) : events);
  const old = $derived(when === 'undated' ? events.filter((e) => e.stale) : []);
  const columns = $derived.by(() => {
    const list = columnsOf(fresh, when, now, { h24: session.prefs.clock24, follows: games.follows, sportName });
    return wide ? fit(list, most, when === 'today' ? 'Later' : when === 'week' ? 'After that' : 'More sports') : list;
  });
  /** The next game of everybody the person follows. */
  const mine = $derived(when === 'undated' ? [] : events.filter(games.follows));

  let sheet = $state(false);
  let sheetOf = $state.raw<Game>();
  function about(g: Game) {
    sheetOf = g;
    sheet = true;
  }
  // The one in the sheet follows what the server says about it since.
  const shown = $derived(sheetOf && { ...sheetOf, e: all.find((e) => e.key === sheetOf?.e.key) ?? sheetOf.e });
  const press = (g: Game) => (isLive(g.e, clock.now()) && !g.parts ? playGame(g.e, events) : about(g));
  const items = (e: EventCard) => gameMenu(e, events, () => about({ e }));

  let finding = $state(router.match?.query.has('q') ?? false);
  let field = $state<HTMLInputElement>();
  function find() {
    finding = !finding;
    if (!finding) words = '';
    else queueMicrotask(() => field?.focus());
  }
  // A remote starts on the first game, not on the tabs above it, once the games are here.
  let begun = false;
  $effect(() => {
    if (begun || !look.remote || !columns.length) return;
    begun = true;
    void tick().then(() => {
      if (document.activeElement?.closest('.tabs, main') && !document.activeElement.closest('.game'))
        focusFirst(document.querySelector('.board') ?? document);
    });
  });

  let leftovers = $state(false);
  /** When nothing is on: what comes first. */
  const later = $derived(
    when === 'now' && given && !events.length ? data.events({ when: 'today' }).data?.events : undefined,
  );
  const next = $derived(later?.filter((e) => e.begins > now).sort((a, b) => a.begins - b.begins)[0]);
  const go = (w: When) =>
    router.go(router.href('events', { when: w }, { sport: sport || undefined, q: q || undefined }), { replace: true });
</script>

<h1 class="vh">Events</h1>
<div class="head">
  <Tabs label="When" {tabs} value={when} onchange={go} />
  {#if look.frame !== 'phone'}
    <div class="find">
      <Field
        bind:value={words}
        label="Find a team or a league"
        quiet
        icon="search"
        placeholder="Find a team or a league"
        clear
      />
    </div>
  {/if}
</div>
{#if chips.length > 2 || q}
  <div class="sports">
    <div class="line">
      <Chips label="Sport" {chips} value={sport} onchange={(s) => router.query({ sport: s || undefined })} />
    </div>
    {#if look.frame === 'phone'}<IconButton
        icon={finding ? 'close' : 'search'}
        label={finding ? 'Stop searching' : 'Find a team or a league'}
        onclick={find}
      />{/if}
  </div>
{/if}
{#if look.frame === 'phone' && finding}
  <div class="find phone">
    <Field
      bind:el={field}
      bind:value={words}
      label="Find a team or a league"
      quiet
      icon="search"
      placeholder="Find a team or a league"
      clear
    />
  </div>
{/if}

<!-- An empty answer kept from before is waited out: it is no proof that there are still no games. -->
{#if given && (answer.confirmed || given.events.length)}
  {#if mine.length}
    <div class="mine">
      <Shelf title="Your teams" items={mine} width={17} height={8.25} key={(e) => e.key} name="teams" first>
        {#snippet item(e, x)}
          <EventTile
            event={e}
            tabindex={x?.tabindex}
            menu={() => items(e)}
            onpress={(click) => (click.preventDefault(), press({ e }))}
            onfeed={(f) => playGame(e, events, f.source)}
          />
        {/snippet}
      </Shelf>
    </div>
  {/if}
  {#if columns.length}
    {#if when === 'undated'}
      <p class="t-body ink-2 say">Your provider gives no time for these. Open one to see whether it's on.</p>
    {/if}
    <Board {columns} byTime={when === 'week'} {wide} onpress={press} {items} />
  {:else if !old.length && answer.confirmed}
    {#if sport && all.length}
      <!-- Nothing in the chosen sport, which says nothing about the others. -->
      <EmptyState title="No games {SPAN[when]} in this sport" say="There are games in other sports." icon="events">
        <Button kind="primary" onclick={() => router.query({ sport: undefined })}>Show all sports</Button>
      </EmptyState>
    {:else if q}
      <EmptyState
        title="No matching games"
        say={inWeek ? 'Try another day, or search for the league.' : 'Try another team or league.'}
        icon="search"
      >
        {#if inWeek}<Button kind="primary" onclick={() => go('week')}>Show this week</Button>{/if}
        <Button onclick={() => (words = '')}>Clear search</Button>
      </EmptyState>
    {:else if when === 'now'}
      <EmptyState
        title="No games right now"
        say={next
          ? `Next is ${next.title}, ${atClock(around(next.begins, now, session.prefs.clock24))}.`
          : inWeek
            ? "See what's coming up this week."
            : 'Games appear here when your provider lists them.'}
        icon="events"
      >
        {#if next}<Button kind="primary" icon="bell" onclick={() => about({ e: next })}>{next.title}</Button>{/if}
        {#if next || inWeek}
          <Button onclick={() => go(next ? 'today' : 'week')}>{next ? 'Show today' : 'Show this week'}</Button>
        {/if}
      </EmptyState>
    {:else if when === 'undated'}
      <EmptyState title="All games have a time" say="Nothing is listed without one." icon="events" />
    {:else}
      <EmptyState
        title="No games {SPAN[when]}"
        say={session.kid
          ? 'Only games this profile may watch appear here.'
          : 'Games appear here when your provider lists them.'}
        icon="events"
      >
        {#if when === 'today' && inWeek}<Button kind="primary" onclick={() => go('week')}>Show this week</Button>{/if}
      </EmptyState>
    {/if}
  {/if}
  {#if old.length}
    <div class="old">
      <Button kind="quiet" onclick={() => (leftovers = !leftovers)} aria-expanded={leftovers}>
        <span class="fold">
          <Icon name={leftovers ? 'down' : 'right'} size={1} />From earlier days ({old.length})
        </span>
      </Button>
      {#if leftovers}
        <Board
          columns={fit(
            columnsOf(old, 'undated', now, { h24: false, follows: games.follows, sportName }),
            wide ? most : 1,
            'More sports',
          )}
          byTime={false}
          {wide}
          onpress={about}
          {items}
        />
      {/if}
    </div>
  {/if}
{:else if answer.error}
  <EmptyState title="Couldn't load events" say={answer.error.message} icon="refresh">
    <Button kind="primary" onclick={() => void answer.refresh()}>Try again</Button>
  </EmptyState>
{:else}
  <div class={['wait', { wide }]}>
    {#each { length: wide ? Math.min(most, 4) : 2 }, c (c)}
      <div>
        <p class="t-title"><Skeleton w="6rem" /></p>
        {#each [0, 1, 2, 3] as i (i)}<Skeleton kind="tube" w="100%" h="3.5rem" />{/each}
      </div>
    {/each}
  </div>
{/if}

<GameSheet bind:open={sheet} game={shown} among={events} />

<style>
  .head {
    position: relative;
    container-type: inline-size;
  }
  .find {
    position: absolute;
    right: 0;
    bottom: 0.375rem;
    width: 17rem;
  }
  .phone {
    position: static;
    width: auto;
    margin-top: var(--s12);
  }
  /* Where large text makes the tabs run into the search field, the field has a line of its own. */
  @container (max-width: 50rem) {
    .find {
      position: static;
      margin-top: var(--s12);
    }
  }
  .sports {
    display: flex;
    align-items: center;
    margin-top: var(--s12);
  }
  .line {
    flex: 1;
    min-width: 0;
    margin-left: calc(-1 * var(--gutter));
    padding-left: var(--gutter);
    overflow: hidden;
  }
  /* What goes on past the edge fades there: a word cut in half reads as a mistake. */
  .line :global(.chips) {
    margin-right: 0;
    padding-right: var(--s32);
    mask-image: linear-gradient(to right, var(--video) calc(100% - 2rem), transparent);
  }
  .mine {
    margin-top: var(--s16);
  }
  .sports + :global(.board),
  .mine + :global(.board) {
    margin-top: var(--s16);
  }
  .say {
    max-width: 44rem;
    margin: var(--s16) 0 var(--s8);
  }
  .old {
    margin-top: var(--s24);
  }
  .fold {
    display: inline-flex;
    align-items: center;
    gap: var(--s8);
  }
  .wait {
    display: grid;
    gap: var(--s16);
    margin-top: var(--s24);
  }
  .wait.wide {
    grid-template-columns: repeat(4, minmax(0, 24rem));
  }
  .wait > div {
    display: grid;
    gap: 0.3125rem;
  }
</style>
