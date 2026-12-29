<script lang="ts">
  import { onMount } from 'svelte';
  import { events, marks, session, type Scope } from '../lib/api';
  import { removeList, setHidden } from '../lib/api/acts';
  import { clock } from '../lib/clock.svelte';
  import { keys } from '../lib/focus';
  import { GUIDE_KEYS } from '../lib/focus/keymap-guide';
  import { many } from '../lib/format/words';
  import { daysOn, midnight, primeTime, timeOn } from '../lib/guide/axis';
  import { useLineup } from '../lib/guide/lineup';
  import { canReplay, menuOf, phaseOf, programs, replay, watch, type On } from '../lib/guide/programs.svelte';
  import { guideOf } from '../lib/guide/source.svelte';
  import { look, starHint } from '../lib/look.svelte';
  import { afterFrame } from '../lib/quiet';
  import { player } from '../lib/player';
  import { Button, EmptyState, rem, type MenuItems } from '../lib/ui';
  import type { Program } from '../lib/api/model';
  import { router } from '../router';
  import { part } from '../lib/part';
  import Grid, { type Place, type Pointed } from '../guide/Grid.svelte';
  import ListSheet from '../guide/ListSheet.svelte';
  import NoChannels from '../guide/NoChannels.svelte';
  import NowList from '../guide/NowList.svelte';
  import ProgramSheet from '../guide/ProgramSheet.svelte';
  import Rail from '../guide/Rail.svelte';
  import Reader from '../guide/Reader.svelte';
  import ScopeChips from '../guide/ScopeChips.svelte';
  import ScopeDrawer from '../guide/ScopeDrawer.svelte';
  import Strip from '../guide/Strip.svelte';
  import TvTop from '../guide/TvTop.svelte';

  const scope = $derived(router.match?.params.scope ?? 'mine');
  let filter = $state(router.match?.query.get('q') ?? '');
  let q = $state(router.match?.query.get('q') ?? '');
  // Typing is answered as it happens; a pause this short is not felt and saves most of the questions.
  $effect(() => {
    const next = filter.trim();
    if (next === q) return;
    const wait = setTimeout(
      () => {
        q = next;
        router.query({ q: next || undefined });
      },
      next ? 90 : 0,
    );
    return () => clearTimeout(wait);
  });
  const source = $derived(guideOf(scope, q));

  // ---- the frame: a grid from 700 pixels on, a list below, and one of its own across the room ----

  const roomy = matchMedia('(min-width: 700px)');
  let isRoomy = $state(roomy.matches);
  // Too short in the text's size for a row of the grid between its tools and its reader: the list scrolls as a page, and
  // a row's menu and sheet do what the reader did.
  const squeezed = matchMedia('(max-height: 22em), (max-width: 39em) and (max-height: 34em)');
  let isSqueezed = $state(squeezed.matches);
  // Counted in the text's size: beside the rail and under the reader's buttons, large text needs a wider window. The
  // second is what the picture beside the reader needs on top of that.
  const spread = matchMedia('(min-width: 60rem)');
  let isSpread = $state(spread.matches);
  const vast = matchMedia('(min-width: 68rem)');
  let isVast = $state(vast.matches);
  let height = $state(innerHeight);
  const sized = () => (
    (isRoomy = roomy.matches),
    (isSqueezed = squeezed.matches),
    (isSpread = spread.matches),
    (isVast = vast.matches)
  );
  // A text size that changes while the page is open is no change of the window to all of these.
  $effect(() => {
    void rem();
    sized();
  });
  onMount(() => {
    const tall = () => (height = innerHeight);
    const widths = [roomy, squeezed, spread, vast];
    widths.forEach((m) => m.addEventListener('change', sized));
    addEventListener('resize', tall);
    return () => {
      widths.forEach((m) => m.removeEventListener('change', sized));
      removeEventListener('resize', tall);
    };
  });
  const shape = $derived(
    look.frame === 'tv'
      ? 'tv'
      : !isRoomy || isSqueezed
        ? 'list'
        : look.frame === 'desktop' && isSpread
          ? 'wide'
          : 'mid',
  );
  const size = $derived(
    shape === 'tv'
      ? { head: 14, row: 3.25, minute: 0.4 }
      : { head: shape === 'mid' ? 11.75 : 14.5, row: look.density === 'compact' ? 3 : 3.75, minute: 0.375 },
  );
  /** Everything under the bars, whatever the frame has to say above the page. */
  let root = $state<HTMLElement>();
  /** Only when it is not just the bar: the styles know that one, and the first drawing is right at once. */
  let above = $state<number>();
  $effect(() => {
    void events.up;
    void session.problem;
    void look.frame;
    if (!root) return;
    const el = root;
    const frame = requestAnimationFrame(() => {
      const top = el.getBoundingClientRect().top + scrollY;
      const bar = document.querySelector('header.bar')?.clientHeight ?? 0;
      above = Math.abs(top - bar) < 1 ? undefined : top;
    });
    return () => cancelAnimationFrame(frame);
  });

  // ---- what people are looking at ----

  let grid = $state<ReturnType<typeof Grid>>();
  let strip = $state<ReturnType<typeof Strip>>();
  let pointed = $state.raw<Pointed>();
  let edge = $state(0);
  let home = $state(true);
  const place = router.remember<Place | undefined>('guide', () => grid?.where());

  /** "Guide at 8 PM", from the search: the address says when, once. After that the page belongs to whoever moves it. */
  const asked = $derived(router.match?.name === 'guide' ? Number(router.match.query.get('at')) || 0 : 0);
  $effect(() => {
    const t = asked;
    const on = grid;
    if (!t || !on) return;
    const frame = requestAnimationFrame(() => {
      on.goTo(t);
      router.query({ at: undefined });
    });
    return () => cancelAnimationFrame(frame);
  });

  let sheet = $state(false);
  let sheetOf = $state.raw<{ on: On; p: Program }>();
  function about(on: On, p: Program) {
    sheetOf = { on, p };
    sheet = true;
  }

  function go(on: On, index: number, start: () => void) {
    void useLineup(source, index);
    start();
    void on;
  }
  function open(p: Pointed) {
    const program = p.cell?.p;
    if (p.head || !program) return go(p.channel, p.index, () => watch(p.channel, program));
    const now = clock.now();
    const phase = phaseOf(program, now);
    if (phase === 'on') go(p.channel, p.index, () => watch(p.channel, program));
    else if (phase === 'past' && canReplay(p.channel, program, now))
      go(p.channel, p.index, () => replay(p.channel, program));
    else about(p.channel, program);
  }
  const channelItems = (c: On, index: number): MenuItems => {
    const fav = marks.fav(c);
    const [from, view] = [scope, grid];
    return [
      {
        label: 'Channel schedule',
        icon: 'calendar',
        run: () => router.go(router.href('channel', { key: c.key })),
      },
      null,
      {
        label: fav ? 'Remove from favorites' : 'Add to favorites',
        icon: fav ? 'starOn' : 'star',
        hint: 'b',
        run: () => marks.setFavorite(c.key, !fav, c.name),
      },
      { label: 'Add to list', icon: 'plus', run: () => ((listFor = { key: c.key, name: c.name }), (lists = true)) },
      ...(session.kid
        ? []
        : [
            {
              label: 'Edit channel',
              icon: 'edit' as const,
              run: () => ((changeOf = c.key), (changing = true)),
            },
            {
              label: 'Select channels',
              icon: 'check' as const,
              run: () => router.go(router.href('settings', { section: 'channels' }, { list: from })),
            },
          ]),
      {
        label: 'Hide this channel',
        icon: 'close',
        run: () => {
          setHidden(c.key, c.name);
          view?.show(index);
        },
      },
    ];
  };
  function items(p: Pointed): MenuItems {
    const program = p.head ? undefined : p.cell?.p;
    return [
      ...menuOf(p.channel, program, clock.now()),
      program && { label: 'Program details', icon: 'info' as const, hint: 'i', run: () => about(p.channel, program) },
      ...channelItems(p.channel, p.index),
    ];
  }
  const star = (c: On) => marks.setFavorite(c.key, !marks.fav(c), c.name);

  // ---- lists ----

  let changing = $state(false);
  let changeOf = $state<string>();
  let lists = $state(false);
  let listFor = $state<{ key: string; name: string }>();
  let listOf = $state.raw<Scope>();
  function editList(list?: Scope) {
    listFor = undefined;
    listOf = list;
    lists = true;
  }
  /** Gone from the screen at once and deleted when Undo has passed, like a list in the Library. */
  function dropList(list: Scope) {
    removeList(list);
    if (scope === list.id) pick('mine');
  }
  function pick(id: string) {
    drawer = false;
    filter = '';
    q = '';
    router.go(router.href('guide', { scope: id === 'mine' ? undefined : id }), { replace: true });
    if (shape === 'tv') toGrid();
  }
  let drawer = $state(false);

  // ---- time ----

  const day = (by: number) => grid?.goTo(daysOn(edge || clock.now(), by));
  function pickDay(d: number) {
    if (d === midnight(clock.now())) return grid?.goNow();
    const at = new Date((edge || clock.now()) * 1000);
    grid?.goTo(timeOn(d, at.getHours(), at.getMinutes()));
  }
  const toGrid = () => grid?.focus();

  onMount(() => {
    const off = keys.bind(
      'guide',
      {
        now: () => grid?.goNow(),
        tonight: () => grid?.goTo(primeTime(clock.now()).at),
        dayNext: () => day(1),
        dayPrev: () => day(-1),
        pageDown: () => grid?.page(1),
        pageUp: () => grid?.page(-1),
        filter: () => strip?.focusFilter(),
        scopes: () => {
          if (shape !== 'tv') return false;
          drawer = true;
        },
        star: () => {
          if (!pointed) return false;
          star(pointed.channel);
        },
        recordProgram: () => {
          const p = pointed?.cell?.p;
          if (!pointed || !p || p.e <= clock.now()) return false;
          const mine = programs();
          if (mine.records(pointed.channel.key, p))
            void mine.unrecord(pointed.channel, p, mine.recordingOf(pointed.channel.key, p));
          else void mine.record(pointed.channel, p);
        },
        details: () => {
          if (!pointed?.cell?.p) return false;
          about(pointed.channel, pointed.cell.p);
        },
      },
      GUIDE_KEYS,
    );
    const drop = afterFrame(() => {
      if (
        !document.activeElement ||
        document.activeElement === document.body ||
        document.activeElement.tagName === 'MAIN'
      )
        toGrid();
    });
    return () => (off(), drop());
  });

  // The channel that plays is where people come from: it is in sight, unless they left the guide somewhere else.
  let found = place !== undefined;
  $effect(() => {
    if (found || !source.ready || !grid) return;
    found = true;
    const i = player.target ? source.indexOf(player.target.key) : -1;
    if (i > 0) grid.show(i, true);
  });
  const picture = $derived(player.view !== 'none' && shape === 'wide' && isVast && height >= 700);
  /** The narrower reader is as tall as what it holds. */
  let reader = $state(0);
  // How far the tools reach: the small picture in a corner stays under them (frame/MiniPlayer.svelte).
  let tools = $state(0);
  $effect(() => {
    if (!tools || (shape !== 'mid' && shape !== 'wide')) return;
    document.documentElement.style.setProperty('--head', `calc(var(--bar) + ${tools}px)`);
    return () => document.documentElement.style.removeProperty('--head');
  });
  $effect(() => {
    const own = reader ? `${reader}px` : 'var(--reader)';
    const foot = shape === 'wide' ? (picture ? '9.25rem' : '4.5rem') : shape === 'mid' ? own : '0rem';
    document.documentElement.style.setProperty('--foot', foot);
    return () => document.documentElement.style.removeProperty('--foot');
  });
  const empty = $derived(source.ready && source.total === 0 && source.confirmed);
  const corner = $derived(source.total ? many(source.total, 'channel') : '');
</script>

<h1 class="vh">Guide</h1>
{#if shape === 'list'}
  <NowList {source} {scope} {asked} bind:filter onpick={pick} onplay={go} onabout={about} {channelItems} />
{:else}
  <div bind:this={root} class={['guide', shape]} style:--above={above === undefined ? null : `${above}px`}>
    {#if shape === 'wide'}
      <aside>
        <Rail value={scope} onpick={pick} onlist={editList} ondrop={dropList} />
      </aside>
    {/if}
    {#if shape === 'tv'}
      <TvTop p={pointed} />
    {:else}
      <div class="tools" bind:clientHeight={tools}>
        {#if shape === 'mid'}<ScopeChips value={scope} onpick={pick} />{/if}
        <Strip
          bind:this={strip}
          {edge}
          {home}
          extent={source.extent}
          {filter}
          onfilter={(v) => (filter = v)}
          onenter={toGrid}
          onnow={() => (grid?.goNow(), toGrid())}
          ontime={(t) => (grid?.goTo(t), toGrid())}
          onday={day}
          onpickday={pickDay}
          tight={shape === 'mid'}
        />
      </div>
    {/if}
    <div class="field">
      <Grid
        bind:this={grid}
        bind:edge
        bind:home
        {source}
        {size}
        {place}
        {corner}
        onpoint={(p) => (pointed = p)}
        onopen={open}
        onstar={star}
        {items}
        onleft={() => {
          if (shape === 'tv') drawer = true;
          else document.querySelector<HTMLElement>('.guide .rail [aria-current]')?.focus();
        }}
        ontype={(text) => strip?.focusFilter(text)}
      />
      {#if empty}
        <div class="over">
          <NoChannels {scope} q={source.q} star="{starHint()}." onpick={pick} onclear={() => (filter = '')} />
        </div>
      {:else if source.problem && (!source.ready || (!source.confirmed && !source.total))}
        <div class="over">
          <EmptyState title="Couldn't load the guide" say={source.problem.message} icon="refresh">
            <Button kind="primary" onclick={() => source.retry()}>Try again</Button>
          </EmptyState>
        </div>
      {/if}
    </div>
    {#if shape !== 'tv'}<Reader
        p={pointed}
        {items}
        {picture}
        tight={shape === 'mid'}
        bind:tall={reader}
        onopen={(p) => p.cell?.p && about(p.channel, p.cell.p)}
      />{/if}
  </div>
  {#if shape === 'tv'}<ScopeDrawer
      bind:open={drawer}
      value={scope}
      onpick={pick}
      onlist={editList}
      ondrop={dropList}
      onaway={toGrid}
    />{/if}
{/if}

<ProgramSheet bind:open={sheet} of={sheetOf} />
{#if changeOf}
  {#await part( () => import('../channel/ChangeSheet.svelte'), () => void (changeOf = undefined) ) then m}<m.default
      bind:open={changing}
      of={changeOf}
    />{/await}
{/if}
<ListSheet bind:open={lists} channel={listFor} list={listOf} onmade={(l) => pick(l.id)} />

<style>
  /* The page is exactly as tall as the window: the grid scrolls, not the page. */
  .guide {
    --above: calc(var(--bar) + env(safe-area-inset-top, 0px));
    --edge: calc(var(--s48) + var(--tabs) + var(--dock));
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: auto minmax(0, 1fr) auto;
    height: calc(100vh - var(--above) - var(--tabs) - var(--dock));
    height: calc(100dvh - var(--above) - var(--tabs) - var(--dock));
    margin: calc(-1 * var(--s16)) calc(-1 * var(--gutter)) calc(-1 * var(--edge));
    overflow: hidden;
  }
  .wide {
    grid-template-columns: 13.75rem minmax(0, 1fr);
  }
  .wide aside {
    grid-row: 1 / 3;
    min-height: 0;
    padding-top: 0.5rem;
  }
  .wide > :global(.reader) {
    grid-column: 1 / -1;
  }
  .field {
    position: relative;
    min-height: 0;
    min-width: 0;
  }
  .tools {
    min-width: 0;
  }
  .over {
    position: absolute;
    inset: 2rem 0 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: center;
    /* What is taller than the room, at large text, begins at the top and scrolls. */
    align-content: safe center;
    overflow-y: auto;
    background: var(--glass-0);
  }
  .mid {
    --inset: var(--gutter);
  }
  .tv {
    --above: calc(var(--bar) + 0.75rem);
    --inset: 0rem;
    /* Six rows and the ruler: with text read from the sofa, what a program is about needs the rest. In a window taller than a TV that is
       as much as its picture takes (TvTop.svelte), and there are more rows. */
    grid-template-rows: minmax(0, calc(42vw * 9 / 16 + 1.25rem)) minmax(21.5rem, 1fr);
    height: calc(100vh - var(--above) - 1.5rem);
    margin: calc(-1 * var(--s16)) calc(-1 * var(--gutter)) -30vh;
    padding: 0 var(--gutter);
  }
</style>
