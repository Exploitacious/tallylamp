<script lang="ts">
  import { tick } from 'svelte';
  import { data, marks, session } from '../lib/api';
  import { setHidden } from '../lib/api/acts';
  import type { Program } from '../lib/api/model';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, dayName, left, midway, through } from '../lib/format/time';
  import { many } from '../lib/format/words';
  import { play } from '../lib/actions';
  import { midnight } from '../lib/guide/axis';
  import { actsOf, programs, canReplay, cardOf, flagOf, watch, whenOf, type On } from '../lib/guide/programs.svelte';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { Button, Chips, EmptyState, IconButton, menu, Plate, Progress, Sheet, Skeleton } from '../lib/ui';
  import GuideLine from '../channel/GuideLine.svelte';
  import RecordByTime from '../channel/RecordByTime.svelte';
  import Variants from '../channel/Variants.svelte';
  import ListSheet from '../guide/ListSheet.svelte';
  import ProgramSheet from '../guide/ProgramSheet.svelte';
  import Schedule from '../guide/Schedule.svelte';
  import { router } from '../router';
  import { part } from '../lib/part';

  const key = $derived(router.match?.params.key ?? '');
  const at = Number(router.match?.query.get('at')) || undefined;
  const page = $derived(data.channel(key));
  const c = $derived(page.data);
  let changing = $state(false);
  const on = $derived<On | undefined>(
    c && {
      key: c.card.key,
      name: c.card.title,
      number: c.card.number,
      logo: c.card.logo,
      plate: c.card.plate,
      hue: c.card.hue,
      fav: c.card.fav,
      catchup: c.channel.catchup,
    },
  );
  $effect(() => {
    if (c) router.title = c.card.title;
  });

  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const list = $derived(c?.schedule ?? []);
  const current = $derived(list.find((p) => p.s <= now && now < p.e));
  const next = $derived(list.find((p) => p.s >= (current?.e ?? now)));
  const detail = $derived(current ? data.program(key, current.s) : undefined);
  const about = $derived(detail?.data?.program.s === current?.s ? detail?.data : undefined);
  const acts = $derived(
    (on && current ? actsOf(on, current, now, about?.actions) : []).filter((a) => a.id !== 'record-series'),
  );
  const series = $derived(on && current ? actsOf(on, current, now).find((a) => a.id === 'record-series') : undefined);

  /** The reel that is still running: how far back the house can go without asking the provider. */
  const reel = $derived.by(() => {
    const last = c?.reel?.[c.reel.length - 1];
    if (!last) return undefined;
    const from = Math.floor(new Date(last.from).getTime() / 1000);
    const to = Math.floor(new Date(last.to).getTime() / 1000);
    return to > now - 120 && now - from > 120 ? from : undefined;
  });

  const past = $derived(!!on && list.some((p) => p.e <= now && canReplay(on, p, now)));
  let showPast = $state(at !== undefined && at < clock.now());
  let schedule = $state<ReturnType<typeof Schedule>>();
  const days = $derived.by(() => {
    if (!on) return [];
    const seen = new Set<number>();
    for (const p of list) if (p.e > now || canReplay(on, p, now)) seen.add(midnight(p.s));
    return [...seen].sort((a, b) => a - b);
  });
  let day = $state<string>();
  async function toDay(d: number) {
    day = String(d);
    if (d < midnight(now) && !showPast) {
      showPast = true;
      await tick();
    }
    schedule?.show(d === midnight(now) ? 'now' : d, 'smooth');
  }
  /** What is over comes in above without moving what people are looking at. */
  async function earlier() {
    const row = document.querySelector('[data-now]') ?? document.querySelector('[data-s]');
    const before = row?.getBoundingClientRect().top ?? 0;
    showPast = true;
    await tick();
    scrollBy({ top: (row?.getBoundingClientRect().top ?? 0) - before - 220, behavior: 'instant' });
  }

  let sheet = $state(false);
  let sheetOf = $state.raw<{ on: On; p: Program }>();
  let lists = $state(false);
  let byTime = $state(false);
  let versions = $state(false);
  /** Up and down go on through the list this channel was found in, if it is in it. */
  function start() {
    if (!player.lineup.some((x) => x.key === key)) player.lineup = [];
  }
  const fav = $derived(!!c && marks.fav(c.card));
  const spec = $derived(c && Object.values(c.measured ?? {})[0]);
  function more(e: MouseEvent) {
    if (!c) return;
    const card = c.card;
    menu.open(
      [
        { label: 'Add to list', icon: 'plus', run: () => (lists = true) },
        series && { label: 'Record series', note: current?.t, icon: 'loop', run: series.run },
        session.features?.recording !== false && {
          label: 'Schedule a recording',
          icon: 'record',
          note: 'Choose the start and end times yourself',
          run: () => (byTime = true),
        },
        look.frame === 'phone' && { label: 'Feeds', icon: 'quality', run: () => (versions = true) },
        null,
        {
          label: 'Hide this channel',
          icon: 'close',
          run: () => setHidden(card.key, card.title),
        },
      ],
      { at: e.currentTarget as Element, title: c.card.title },
    );
  }
  const facts = $derived(
    c
      ? [
          c.card.number ? `Channel ${c.card.number}` : '',
          c.channel.market ?? '',
          c.channel.catchup ? `Catch-up for ${many(c.channel.catchup, 'day')}` : '',
          look.frame === 'phone' ? '' : (spec ?? ''),
        ].filter(Boolean)
      : [],
  );
</script>

{#if c && on}
  <div class={['page', look.frame]}>
    <div class="main">
      <!-- One thing to a remote: with a button of the card in focus, the channel's name stays in sight. -->
      <div data-reveal>
        <header>
          <Plate
            name={c.card.title}
            logo={c.card.logo}
            plate={c.card.plate}
            hue={c.card.hue}
            width={look.frame === 'phone' ? 5 : 7.5}
          />
          <div class="who">
            <h1 class="t-title cut-2">{c.card.title}</h1>
            <p class="t-label ink-2 num facts">
              {#each facts as f (f)}<span>{f}</span>{/each}
            </p>
          </div>
          <div class="tools">
            <IconButton
              icon={fav ? 'starOn' : 'star'}
              label={fav ? 'Remove from favorites' : 'Add to favorites'}
              pressed={fav}
              onclick={() => marks.setFavorite(c.card.key, !fav, c.card.title)}
            />
            <IconButton icon="more" label="More" onclick={more} />
          </div>
        </header>

        <section class="now tube" data-hue={current?.h ?? c.card.hue} aria-label="On now">
          {#if current}
            <p class="t-label ink-2 num">
              {whenOf(current, now, h24)}{#if flagOf(current)}, <span class="flag">{flagOf(current)}</span>{/if}
            </p>
            <h2 class="t-title cut-3">{current.t}</h2>
            {#if current.sub}<p class="t-label ink-2">{current.sub}</p>{/if}
            <p class="t-body desc">
              {#if about}{about.desc ?? ''}
              {:else if detail?.error}
                Couldn't load the description. {detail.error.message}
                <Button size="s" kind="quiet" busy={detail.busy} onclick={() => void detail.refresh()}>
                  Try again
                </Button>
              {:else}<Skeleton w="80%" />{/if}
            </p>
            <div class="time">
              <Progress value={through(current.s, current.e, now)} hue label={left(current.e - now)} />
              <span class="t-small num">{left(current.e - now)}</span>
            </div>
          {:else}
            <h2 class="t-title">
              {c.card.lock === 'shut' ? 'Locked' : list.length ? 'Between programs' : 'No program information'}
            </h2>
            <p class="t-body desc ink-2">
              {c.card.lock === 'shut'
                ? 'Enter an adult PIN to watch it and see its programs.'
                : list.length
                  ? 'No program information for this time.'
                  : 'You can still watch this channel, or schedule a recording.'}
            </p>
          {/if}
          {#if on}
            <!-- What is booked of a part of it, and what runs now: by its booking, and until when. -->
            {#each [...(current ? programs().partsSaid(on.key, current) : []), ...programs().runningSaid(on.key, current)] as said (said)}<p
                class="t-label"
              >
                {said}
              </p>{/each}
          {/if}
          <div class="do" data-nav="row">
            {#if acts.length}
              {#each acts as a (a.id)}
                <Button
                  kind={a.first ? 'primary' : 'plain'}
                  icon={a.icon}
                  pressed={a.on}
                  note={a.id.startsWith('record') ? a.note : undefined}
                  data-autofocus={a.first ? '' : undefined}
                  onclick={() => {
                    if (!/^re(?:cord|mind)/.test(a.id)) start();
                    a.run();
                  }}
                >
                  {a.label}
                </Button>
              {/each}
            {:else}
              <Button kind="primary" icon="play" data-autofocus onclick={() => (start(), watch(on))}>Watch</Button>
            {/if}
            {#if reel}
              <Button
                icon="rewind"
                note="From the live TV buffer"
                onclick={() => (start(), play({ key: c.card.key, start: reel }, cardOf(on, current)))}
              >
                Rewind to {clockTime(reel, h24).replace(/ [AP]M$/, '')}
              </Button>
            {/if}
          </div>
          {#if next}<p class="t-small ink-2 num then">Then {next.t} at {clockTime(next.s, h24)}</p>{/if}
        </section>
      </div>

      {#if list.length}
        <section class="schedule" aria-label="Schedule">
          <div class="days" data-fixed>
            <Chips
              label="Day"
              chips={days.map((d) => ({ value: String(d), label: dayName(d, now) }))}
              value={day ?? String(midnight(now))}
              onchange={(d) => void toDay(Number(d))}
            />
          </div>
          {#if past && !showPast}
            <Button kind="quiet" icon="up" onclick={() => void earlier()}>
              Earlier programs, back to {midway(dayName(days[0] ?? now, now))}
            </Button>
          {/if}
          <Schedule
            bind:this={schedule}
            {on}
            {list}
            {at}
            past={showPast}
            onplay={start}
            onabout={(p) => ((sheetOf = { on, p }), (sheet = true))}
          />
        </section>
      {/if}
    </div>
    {#if look.frame !== 'phone'}
      <aside>
        <h2 class="t-head">{c.channel.variants.length > 1 ? 'Feeds' : 'Source'}</h2>
        <Variants {c} onplay={start} />
        <GuideLine {c} />
        {#if !session.kid}
          <div><Button size="s" icon="edit" onclick={() => (changing = true)}>Edit channel</Button></div>
        {/if}
      </aside>
    {/if}
  </div>

  {#if look.frame === 'phone'}
    <Sheet bind:open={versions} title="Feeds">
      <Variants {c} onplay={start} /><GuideLine {c} />
      {#if !session.kid}
        <Button icon="edit" onclick={() => ((versions = false), (changing = true))}>Edit channel</Button>
      {/if}
    </Sheet>
  {/if}
  <ProgramSheet bind:open={sheet} of={sheetOf} />
  <ListSheet bind:open={lists} channel={{ key: c.card.key, name: c.card.title }} />
  <RecordByTime bind:open={byTime} {on} />
  {#if changing}
    {#await part( () => import('../channel/ChangeSheet.svelte'), () => void (changing = false) ) then m}<m.default
        bind:open={changing}
        of={c.card.key}
      />{/await}
  {/if}
{:else if page.error}
  <EmptyState
    title={page.error.status === 404 ? 'Channel not found' : "Couldn't load this channel"}
    say={page.error.status === 404
      ? 'Your provider may have removed or renamed it. Try searching for it.'
      : page.error.message}
    icon={page.error.status === 404 ? 'tv' : 'refresh'}
  >
    {#if page.error.status === 404}
      <Button kind="primary" onclick={() => router.go(router.href('guide'))}>Open the guide</Button>
      <Button onclick={() => router.go(router.href('search'))}>Search</Button>
    {:else}
      <Button kind="primary" onclick={() => void page.refresh()}>Try again</Button>
    {/if}
  </EmptyState>
{:else}
  <div class={['page', look.frame]}>
    <div class="main">
      <header>
        <Skeleton kind="tube" w="7.5rem" h="4.6875rem" />
        <div class="who">
          <p class="t-title"><Skeleton w="12rem" /></p>
          <p class="t-label"><Skeleton w="8rem" /></p>
        </div>
      </header>
      <Skeleton kind="tube" w="100%" h="15rem" />
      {#each [0, 1, 2, 3, 4] as i (i)}<p class="wait"><Skeleton w="{12 + ((i * 7) % 9)}rem" /></p>{/each}
    </div>
  </div>
{/if}

<style>
  .page {
    display: grid;
    grid-template-columns: minmax(0, 50rem) minmax(17rem, 22rem);
    align-items: start;
    justify-content: space-between;
    gap: var(--s48);
  }
  .phone {
    grid-template-columns: minmax(0, 1fr);
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--s16);
    margin-bottom: var(--s16);
  }
  .who {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  h1,
  h2 {
    overflow-wrap: anywhere;
  }
  /* Where the name would get less than a word's width beside them, the buttons stand under it. */
  .phone header {
    flex-wrap: wrap;
  }
  .phone .who {
    flex-basis: 8rem;
  }
  .phone .tools {
    margin-left: auto;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s16);
  }
  .tools {
    display: flex;
    flex: none;
  }
  .now {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: start;
    gap: var(--s4);
    padding: var(--s24);
    background: var(--wash);
  }
  .phone .now {
    padding: var(--s16);
  }
  .flag {
    color: var(--ink-1);
  }
  .desc {
    max-width: 42rem;
    min-height: var(--t-body-l);
  }
  .time {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s12);
    width: min(100%, 26rem);
    margin-top: var(--s8);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: stretch;
    gap: var(--s8);
    margin-top: var(--s12);
  }
  /* On its own wash a plain button needs a step more. */
  .do > :global(.plain:not([aria-pressed='true'])) {
    background: var(--lit);
  }
  .then {
    margin-top: var(--s8);
  }
  .schedule {
    --stand: 3.25rem;
    margin-top: var(--s16);
  }
  .schedule > :global(.quiet) {
    margin-left: calc(-1 * var(--s12));
  }
  .days {
    position: sticky;
    top: calc(var(--bar) + env(safe-area-inset-top, 0px));
    z-index: 2;
    display: flex;
    align-items: center;
    height: var(--stand);
    background: var(--glass-0);
  }
  .days > :global(.chips) {
    flex: 1;
    min-width: 0;
  }
  .page:not(.phone) .days > :global(.chips) {
    margin: 0;
    padding-inline: 0;
  }
  aside {
    position: sticky;
    top: calc(var(--bar) + var(--s16));
    display: grid;
    gap: var(--s8);
    max-height: calc(100vh - var(--bar) - var(--s32));
    padding: 0 var(--s8);
    margin: 0 calc(-1 * var(--s8));
    overflow-y: auto;
    scrollbar-width: thin;
  }
  .wait {
    padding: 1rem 0;
  }
  /* Large text on a narrow phone: what is on takes the smaller role, so that no word of it is broken. */
  @media (max-width: 17rem) {
    :global(:root:not([data-tv])) .now h2 {
      font-size: var(--t-head);
      line-height: var(--t-head-l);
      font-stretch: var(--t-head-w);
    }
  }
  /* At large text the side column would take what the schedule and the name need: it goes under them. */
  @media (max-width: 60rem) {
    :global(:root:not([data-tv])) .page:not(.phone) {
      grid-template-columns: minmax(0, 1fr);
    }
    :global(:root:not([data-tv])) aside {
      position: static;
      max-height: none;
    }
  }
</style>
