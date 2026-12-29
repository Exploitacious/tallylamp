<script lang="ts">
  import { data, house, marks, notices, type Card, type EventCard } from '../lib/api';
  import { clock as time } from '../lib/clock.svelte';
  import { player } from '../lib/player';
  import { look } from '../lib/look.svelte';
  import { ICONS, type IconName } from '../lib/ui/icons';
  import TuningCard from '../lib/ui/TuningCard.svelte';
  import {
    Button,
    CardShelf,
    CardView,
    Chips,
    EmptyState,
    EventTile,
    Field,
    Icon,
    IconButton,
    KeyHint,
    Lamp,
    menu,
    Picks,
    PinPad,
    Plate,
    Poster,
    PosterCard,
    Progress,
    Qr,
    RowCard,
    Select,
    Sheet,
    Skeleton,
    Stepper,
    Switch,
    Tabs,
    TimeText,
    VirtualGrid,
    VirtualRows,
    Wide,
    Wordmark,
  } from '../lib/ui';
  import { router } from '../router';

  // Every component in every state, for building and for looking. Only in development.
  const part = $derived(router.match?.params.part ?? 'all');
  const PARTS = ['type', 'color', 'controls', 'overlays', 'art', 'cards', 'tuning', 'walls'] as const;
  const show = (p: string) => part === 'all' || part === p;

  const home = data.home();
  const row = (id: string) => home.data?.rows.find((r) => r.id === id);
  const events = data.events({ when: 'week' });
  const film = $derived(row('new-films')?.cards[0]);
  const channel = $derived(row('favorites')?.cards[0]);

  let theme = $state(document.documentElement.dataset.theme ?? 'dark');
  let density = $state(document.documentElement.dataset.density ?? 'compact');
  $effect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.dataset.density = density;
  });

  let text = $state('');
  let name = $state('Kitchen iPad');
  let sort = $state('new');
  let genre = $state('all');
  let langs = $state<string[]>(['en']);
  let tab = $state('now');
  let on = $state(true);
  let skip = $state(30);
  let off = $state(false);
  let sheet = $state(false);
  let plain = $state(false);

  const HUES = ['general', 'kids', 'docs', 'sport', 'film', 'news', 'music'] as const;
  const GLASS = ['glass-0', 'glass-1', 'glass-2', 'glass-3', 'glass-4'];
  const INK = ['ink-1', 'ink-2', 'ink-3', 'lamp', 'warn'];
  const bare = $derived<Card[]>([
    { key: 'k1', kind: 'film', title: 'The Weather Station', year: 2024, hue: 'film' },
    { key: 'k2', kind: 'film', title: 'How Bridges Fall', year: 2021, hue: 'docs' },
    { key: 'k3', kind: 'film', title: 'Otter Creek', year: 2023, hue: 'kids' },
    { key: 'k4', kind: 'film', title: 'One More Chorus', year: 2019, hue: 'music' },
    {
      key: 'k5',
      kind: 'film',
      title: 'Extraterrestrial',
      year: 2026,
      hue: 'general',
      progress: { pos: 40, dur: 100, updated: 0 },
    },
    {
      key: 'k6',
      kind: 'film',
      title: 'Dr. Strangely, or How I Learned to Stop Worrying about the Weather',
      year: 1998,
      hue: 'film',
      inHouse: true,
    },
  ]);

  // The tuning card, on a loop of its own so it can be looked at.
  let since = $state(performance.now());
  let clock = $state(0);
  $effect(() => {
    const t = setInterval(() => (clock = performance.now() - since), 100);
    return () => clearInterval(t);
  });
  const stage = $derived(clock < 500 ? 'line' : clock < 4200 ? 'opening' : 'bytes');
  const done = $derived(clock > 5200);
  $effect(() => {
    if (clock > 7600) since = performance.now();
  });

  // A hundred thousand of anything, to see that a wall that long still scrolls.
  const POSTERS = $derived(row('new-films')?.cards ?? []);
  const wallOf = (i: number): Card | undefined => {
    const c = POSTERS[i % Math.max(1, POSTERS.length)];
    return c && { ...c, key: `${c.key}#${i}`, title: `${i + 1}. ${c.title}` };
  };
</script>

<header>
  <h1 class="t-display">Kit</h1>
  <Chips
    label="Part"
    value={part}
    chips={[{ value: 'all', label: 'All' }, ...PARTS.map((p) => ({ value: p as string, label: p }))]}
    onchange={(p) => router.go(`${router.base}kit/${p}`, { replace: true })}
  />
  <div class="line">
    <Select
      inline
      label="Theme"
      bind:value={theme}
      options={[
        { value: 'dark', label: 'Evening' },
        { value: 'light', label: 'Daylight' },
        { value: 'black', label: 'Black' },
      ]}
    />
    <Select
      inline
      label="Spacing"
      bind:value={density}
      options={[
        { value: 'compact', label: 'Compact' },
        { value: 'comfortable', label: 'Comfortable' },
      ]}
    />
    <Button pressed={look.remote} onclick={() => look.setTv(!look.remote)}>TV mode</Button>
    <Button pressed={look.lean} onclick={() => look.setLean(!look.lean)}>Lean</Button>
  </div>
</header>

{#if show('type')}
  <section>
    <h2 class="t-head">Type</h2>
    <p class="t-display">Harrow County General</p>
    <p class="t-title">Everything north of the river</p>
    <p class="t-head">Continue watching</p>
    <p class="t-body measure">
      A conductor, a runaway and a retired judge have one night to decide what they saw. Reading text stays under
      seventy characters a line, in Łódź, Reykjavík and São Paulo too.
    </p>
    <p class="t-label">Resume, 41 min left</p>
    <p class="t-cell">College Hoops: Harrow at Marlow 8:00 to 10:30 PM</p>
    <p class="t-small ink-2">S2 E4, 18 min left</p>
    <div class="line">
      <Wordmark size={2} /><Wordmark size={2} lamp="on" /><Wordmark size={2} lamp="asking" /><Wordmark
        size={2}
        lamp="unknown"
      />
    </div>
  </section>
{/if}

{#if show('color')}
  <section>
    <h2 class="t-head">Color</h2>
    <div class="swatches">
      {#each GLASS as g (g)}<div style:background="var(--{g})"><span class="t-small">{g}</span></div>{/each}
      {#each INK as i (i)}<div class="flat">
          <i style:background="var(--{i})"></i><span class="t-small">{i}</span>
        </div>{/each}
    </div>
    <div class="swatches">
      {#each HUES as h (h)}
        <div data-hue={h} class="bar">
          <i></i><span class="t-label">{h}</span><span class="t-small ink-2">ink-2 on the wash</span>
        </div>
      {/each}
    </div>
    <div class="line t-label">
      <Lamp state="free" />Free <Lamp state="on" />On <Lamp state="asking" />Asking <Lamp state="unknown" />Cannot be
      seen
    </div>
  </section>
{/if}

{#if show('controls')}
  <section>
    <h2 class="t-head">Controls</h2>
    <div class="line">
      <Button kind="primary" icon="play">Resume, 41 min left</Button>
      <Button icon="plus">Watchlist</Button>
      <Button pressed>Following</Button>
      <Button kind="quiet">Not now</Button>
      <Button kind="primary" size="l">Watch Beacon</Button>
      <Button size="s">Small</Button>
      <Button busy>Working on it</Button>
      <Button disabled>Cannot</Button>
      <Button note="Stops the living room TV">Switch to Meridian News</Button>
    </div>
    <div class="line">
      <IconButton icon="star" label="Star" /><IconButton icon="starOn" label="Starred" pressed /><IconButton
        icon="back10"
        n={10}
        label="Back 10 seconds"
        hint="j"
        kind="plain"
      /><IconButton icon="ahead30" n={30} label="Ahead 30 seconds" hint="l" kind="plain" /><IconButton
        icon="more"
        label="More"
        size="s"
      /><IconButton icon="play" label="Play" size="l" kind="over" /><IconButton icon="trash" label="Delete" disabled />
      <KeyHint keys="Mod+k" /><KeyHint keys="Space" /><KeyHint keys="ArrowLeft" />
    </div>
    <div class="forms">
      <Field bind:value={text} label="Filter" quiet icon="search" placeholder="Filter channels" clear />
      <Field bind:value={name} label="What to call this screen" hint="Others see it when this screen is on the line." />
      <Field value="wrong" label="House password" type="password" error="That isn't the house password." />
      <Select
        label="Sort"
        bind:value={sort}
        options={[
          { value: 'new', label: 'New' },
          { value: 'rating', label: 'Rating' },
          { value: 'title', label: 'A to Z', note: 'Without The and A' },
        ]}
      />
      <Switch bind:checked={on} label="Play the next episode" note="With ten seconds to say no." />
      <Switch bind:checked={off} label="Open on the last channel" />
      <Stepper
        label="Skip ahead"
        note="By 5 seconds"
        value={skip}
        min={5}
        max={120}
        step={5}
        words={(v) => `${v} s`}
        onchange={(v) => (skip = v)}
      />
      <Picks
        label="Languages"
        few={4}
        value={langs}
        options={['English', 'Spanish', 'French', 'German', 'Italian', 'Greek'].map((name) => ({
          id: name.slice(0, 2).toLowerCase(),
          name,
        }))}
        onchange={(v) => (langs = v)}
      />
      <Qr text="https://tallylamp.home.arpa/pair?code=KTRXWB" label="An example code" />
      <PinPad
        label="Guest's PIN"
        onpin={async (p) => (p === '1234' ? undefined : "That PIN isn't right. Tries left: 4.")}
      />
    </div>
    <Chips
      label="Genre"
      value={genre}
      onchange={(g) => (genre = g)}
      chips={[
        { value: 'all', label: 'All', count: 26502 },
        { value: 'news', label: 'News', hue: 'news', count: 41 },
        { value: 'sport', label: 'Sports', hue: 'sport', count: 118 },
        { value: 'film', label: 'Movies', hue: 'film' },
        { value: 'kids', label: 'Kids', hue: 'kids' },
        { value: 'docs', label: 'Documentaries', hue: 'docs' },
        { value: 'music', label: 'Music', hue: 'music' },
      ]}
    />
    <Chips
      label="Languages"
      wrap
      value={langs}
      onchange={(l) => (langs = langs.includes(l) ? langs.filter((x) => x !== l) : [...langs, l])}
      chips={[
        { value: 'en', label: 'English' },
        { value: 'fr', label: 'French' },
        { value: 'es', label: 'Spanish' },
      ]}
    />
    <Tabs
      label="When"
      value={tab}
      onchange={(t) => (tab = t)}
      tabs={[
        { value: 'now', label: 'On now', count: 5 },
        { value: 'today', label: 'Today', count: 11 },
        { value: 'week', label: 'This week' },
      ]}
    />
    <div class="icons">
      {#each Object.keys(ICONS) as IconName[] as i (i)}<span title={i}>
          <Icon name={i} n={i === 'back10' ? 10 : i === 'ahead30' ? 30 : undefined} /><small class="t-small ink-3 cut">
            {i}
          </small>
        </span>{/each}
    </div>
  </section>
{/if}

{#if show('overlays')}
  <section>
    <h2 class="t-head">Things that open</h2>
    <div class="line">
      <Button onclick={() => (sheet = true)}>Sheet</Button>
      <Button
        onclick={(e) =>
          menu.open(
            [
              { label: 'Watch', icon: 'play', run: () => undefined },
              { label: 'Start over', icon: 'restart', note: 'From 8:00 PM', run: () => undefined },
              null,
              { label: 'Add to favorites', icon: 'star', hint: 'b', run: () => undefined },
              { label: 'Record', icon: 'record', disabled: true, run: () => undefined },
            ],
            { at: e.currentTarget, title: 'Beacon' },
          )}
      >
        Menu
      </Button>
      <Button onclick={() => notices.say('Joined Living room TV on Fieldhouse', { kind: 'good' })}>Notice</Button>
      <Button
        onclick={() =>
          notices.say('Glass Weather is off your watchlist.', { action: { label: 'Undo', run: () => undefined } })}
      >
        Notice with undo
      </Button>
      <Button
        onclick={() =>
          notices.say("Can't reach Tallylamp. Check that it's running and that you're on the house network.", {
            kind: 'warn',
          })}
      >
        Trouble
      </Button>
      <Button
        onclick={() =>
          house.ask({
            id: 'kit',
            title: 'Mila wants to watch Crest',
            body: 'Your place is kept if you say yes.',
            options: [
              { id: 'yes', label: 'Let them' },
              { id: 'no', label: 'Keep watching' },
            ],
            deadline: time.now() + 20,
            default: 'no',
          })}
      >
        Question
      </Button>
    </div>
    <div class="line top">
      <EmptyState title="Nothing kept yet" say="Press the star on a channel to keep it here." icon="star">
        <Button>Open the guide</Button>
      </EmptyState>
      <EmptyState small title="No games right now" say="Look at what is coming up today." />
      <div class="wait">
        <p class="t-head"><Skeleton w="60%" /></p>
        <Skeleton kind="tube" ratio="16 / 9" />
        <p class="t-label"><Skeleton w="80%" /></p>
        <p class="t-small"><Skeleton w="45%" /></p>
        <Skeleton kind="cell" />
      </div>
    </div>
  </section>
  <Sheet bind:open={sheet} title="Record College Hoops">
    <p class="t-body ink-2">Tonight, 8:00 to 10:30 PM on Fieldhouse. The line will be busy while it records.</p>
    <Switch bind:checked={plain} label="Every episode" note="New ones only, on this channel." />
    {#snippet actions()}
      <Button onclick={() => (sheet = false)}>Not now</Button>
      <Button kind="primary" onclick={() => (sheet = false)}>Record</Button>
    {/snippet}
  </Sheet>
{/if}

{#if show('art')}
  <section>
    <h2 class="t-head">Art, and what stands in for it</h2>
    <div class="line top">
      {#each (row('favorites')?.cards ?? []).slice(0, 6) as c (c.key)}<Plate
          name={c.title}
          logo={c.logo}
          plate={c.plate}
          hue={c.hue}
          width={6}
        />{/each}
      {#each ['Capitol Desk', 'Comet Kids', 'The Paddock', 'Wild Coast', 'Encore Hall', 'CNX 4'] as n, i (n)}<Plate
          name={n}
          hue={HUES[i + 1]}
          width={6}
        />{/each}
    </div>
    <div class="sleeves">
      {#each bare as card (card.key)}<Poster {card} />{/each}
      {#each bare.slice(0, 3) as card (card.key)}<div class="two"><Wide {card} /></div>{/each}
    </div>
  </section>
{/if}

{#if show('cards')}
  <section>
    <h2 class="t-head">Cards</h2>
    {#each home.data?.rows.slice(0, 5) ?? [] as r (r.id)}<CardShelf row={r} />{/each}
    <div class="tiles">
      {#each (events.data?.events ?? []).slice(0, 7) as e (e.key)}<EventTile event={e as EventCard} />{/each}
      {#if channel}<CardView card={{ ...channel, on: undefined }} />{/if}
    </div>
    <div class="cols">
      <div>
        {#if channel}<RowCard card={{ ...channel, fav: true }} active />{/if}
        {#if film}<RowCard card={film} />{/if}
        {#each (row('continue')?.cards ?? []).slice(0, 2) as c (c.key)}<RowCard card={c} />{/each}
      </div>
      <div class="times t-label">
        <span>clock <TimeText at={1798000200} /></span><span>
          range <TimeText at={1798000200} to={1798005600} as="range" />
        </span><span>when <TimeText at={1798000200} as="when" /></span>
        <Progress value={0.4} label="Forty percent" /><Progress value={0.3} more={0.7} label="Thirty, seventy here" />
      </div>
      {#if film}<div class="one">
          <PosterCard
            card={{ ...film, progress: { pos: 50, dur: 90, updated: 0 }, inHouse: true, seen: marks.seen(film) }}
          />
        </div>{/if}
    </div>
  </section>
{/if}

{#if show('tuning')}
  <section>
    <h2 class="t-head">The tuning card</h2>
    <div class="tuners">
      <div class="set big">
        <TuningCard name="Meridian News" sub="World This Hour" tune={done ? undefined : { since, stage, say: '' }} />
      </div>
      <div class="set">
        <TuningCard name="The Lighthouse Accord" sub="2023" tune={{ since: since - 5000, stage: 'opening', say: '' }} />
      </div>
      <div class="set">
        <TuningCard name="Fieldhouse Deportes" failure={{ say: "The provider isn't answering." }}>
          {#snippet actions()}<Button kind="primary" size="s">Try again</Button>{/snippet}
        </TuningCard>
      </div>
      <div class="set tiny"><TuningCard name="Beacon" tune={{ since, stage: 'opening', say: '' }} /></div>
    </div>
    <p class="t-small ink-3">Player: {player.status}</p>
  </section>
{/if}

{#if show('walls') && POSTERS.length}
  <section>
    <h2 class="t-head">A list and a wall of 100,000</h2>
    <div class="list">
      <VirtualRows total={100_000} get={wallOf} height={4.25} label="Long list" name="kit-rows">
        {#snippet row(card, x)}{#if card}<RowCard {card} tabindex={x.tabindex} />{/if}{/snippet}
      </VirtualRows>
    </div>
    <VirtualGrid total={100_000} get={wallOf} label="Long wall" name="kit-wall">
      {#snippet item(card, x)}{#if card}<PosterCard {card} width={x.width} tabindex={x.tabindex} />{/if}{/snippet}
    </VirtualGrid>
  </section>
{/if}

<style>
  header,
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
    margin-bottom: var(--s48);
  }
  .measure {
    max-width: 36rem;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s12);
  }
  .top {
    align-items: flex-start;
    gap: var(--s24);
  }
  .swatches {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
    gap: 2px;
  }
  .swatches > div {
    display: grid;
    align-content: end;
    height: 5rem;
    padding: var(--s8);
    box-shadow: inset 0 0 0 1px var(--line-1);
  }
  .swatches i {
    display: block;
    width: 1.5rem;
    height: 1.5rem;
    margin-bottom: auto;
  }
  .swatches .bar {
    background: var(--wash);
  }
  .bar i {
    background: var(--mark);
  }
  .forms {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(17rem, 1fr));
    gap: var(--s16) var(--s32);
    align-items: end;
  }
  .icons {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.5rem, 1fr));
    gap: var(--s16) var(--s8);
  }
  .icons span {
    display: grid;
    justify-items: center;
    gap: 0.375rem;
  }
  .icons small {
    max-width: 100%;
  }
  .wait {
    width: 16rem;
    padding-top: var(--s48);
  }
  .wait > :global(.tube) {
    margin-block: var(--s8);
  }
  .sleeves {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
    gap: var(--s16);
  }
  .two {
    grid-column: span 2;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: var(--s12);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr));
    gap: var(--s32);
  }
  .times {
    display: grid;
    align-content: start;
    gap: var(--s12);
  }
  .one {
    width: 10.5rem;
  }
  .tuners {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
    gap: var(--s16);
  }
  .set {
    position: relative;
    aspect-ratio: 16 / 9;
    border-radius: var(--tube);
    overflow: hidden;
    background: var(--video);
  }
  .big {
    grid-row: span 3;
  }
  .tiny {
    width: 7rem;
  }
  .list {
    height: 24rem;
    overflow: auto;
    margin-inline: calc(-1 * var(--s8));
  }
  @media (max-width: 999px) {
    .tuners {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
