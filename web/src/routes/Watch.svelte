<script lang="ts">
  import { part } from '../lib/part';
  import { onMount, tick, untrack } from 'svelte';
  import { data, marks, notices, session, type Card } from '../lib/api';
  import { starting } from '../lib/actions';
  import { focus, focusFirst, keys } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { byItself } from '../lib/resume';
  import { player } from '../lib/player';
  import { skippable } from '../lib/player/scrub';
  import { takeLeft } from '../lib/player/memory';
  import { clock } from '../lib/clock.svelte';
  import { beforeWords } from '../lib/format/before';
  import { clockTime, place } from '../lib/format/time';
  import { calledOf } from '../lib/format/words';
  import { Button, IconButton, menu } from '../lib/ui';
  import { router } from '../router';
  import Banner from '../watch/Banner.svelte';
  import Bars from '../watch/Bars.svelte';
  import Buttons from '../watch/Buttons.svelte';
  import Company from '../watch/Company.svelte';
  import End from '../watch/End.svelte';
  import Facts from '../watch/Facts.svelte';
  import Flash from '../watch/Flash.svelte';
  import NextUp from '../watch/NextUp.svelte';
  import { second } from '../watch/second/second.svelte';
  import { recordMenu, canRecord, running } from '../watch/record.svelte';
  import { stage, type Panel } from '../watch/stage.svelte';
  import { PLAYER_KEYS } from '../lib/focus/keymap-player';
  import { named } from '../lib/focus/named';
  import { louder, playPause, skip, skipBy } from '../watch/surface';
  import Timeline from '../watch/Timeline.svelte';
  import Titles from '../watch/Titles.svelte';
  import { upNext } from '../watch/upnext.svelte';

  /*
   * The player. The picture, its last frame, the subtitles and the tuning card are drawn by frame/VideoHost.svelte under this page;
   * here is what lies over them, or under them on a phone held upright.
   */
  const key = $derived(router.match?.params.key ?? '');
  const deck = stage.deck;
  const stacked = $derived(stage.stacked);
  const live = $derived(player.isLive);
  const channel = $derived(player.card?.kind === 'channel' || player.card?.kind === 'event');
  const remote = $derived(look.remote);
  /** The controls lie over the picture and may go away. */
  const shown = $derived(stacked || (deck.shown && stage.panel !== 'strip'));
  const up = $derived(!stacked && shown);
  const noFoot = $derived(!shown || stage.panel === 'keep' || (stage.low && player.tune?.how === 'card'));
  /** Nothing to press on a card that says why there is no picture, except the way out and other channels. */
  const usable = $derived(!!player.session && player.status !== 'failed' && !player.tune && !player.zapping);
  /**
   * Another than what is loaded is asked about, over its name: nothing of the old one's picture, place and details
   * belongs beside that.
   */
  const away = $derived(
    !!player.session && player.elsewhere && (player.status === 'conflict' || player.tune?.how === 'card'),
  );
  const skipTo = $derived(
    player.session && !live ? skippable(player.position, player.duration, player.session.chapters) : undefined,
  );
  let bottom = $state<HTMLElement>();
  let pane = $state<HTMLElement>();
  /** On a TV nothing shows a tooltip: the name of the button in focus stands above it. */
  let focused = $state({ say: '', x: 0 });
  let unname: (() => void) | undefined;
  /** The channel before this one, offered for a few seconds after a change. */
  let offer = $state.raw<Card>();
  const recordings = data.recordings();

  const later = (load: () => Promise<{ default: import('svelte').Component }>) => {
    let had: Promise<{ default: import('svelte').Component }> | undefined;
    // One that did not come is let go of, its panel closed, so that the next press asks again.
    return () =>
      (had ??= part(load, () => {
        had = undefined;
        asked = asked.filter((p) => p !== stage.panel);
        stage.panel = '';
      }));
  };
  const PANELS: Partial<Record<Panel, () => Promise<{ default: import('svelte').Component }>>> = {
    keep: later(() => import('../watch/Keep.svelte')),
    episodes: later(() => import('../watch/Episodes.svelte')),
    tracks: later(() => import('../watch/Tracks.svelte')),
    quality: later(() => import('../watch/Quality.svelte')),
    screens: later(() => import('../watch/Screens.svelte')),
    second: later(() => import('../watch/second/Picker.svelte')),
  };
  const small = later(() => import('../watch/second/Second.svelte'));
  const strip = later(() => import('../watch/Strip.svelte') as never) as () => Promise<
    typeof import('../watch/Strip.svelte')
  >;
  const list = later(() => import('../watch/EpisodeList.svelte') as never) as () => Promise<
    typeof import('../watch/EpisodeList.svelte')
  >;
  /** Sheets that were opened stay for their way out. */
  let asked = $state<Panel[]>([]);
  $effect(() => {
    const p = stage.panel;
    if (p && PANELS[p] && !asked.includes(p)) asked = [...asked, p];
  });

  // ---- what plays, and the address ----

  /** Opened by its address: a reload, a bookmark, a link from another screen. Anything pressed in the app has started already. */
  function begin() {
    if (leaving || !key || player.target?.key === key || starting.key === key) return;
    const left = takeLeft();
    if (left && left.target.key === key) return player.restore(left);
    void player.play({ key }, { again: byItself(key) });
    // A name for the card, from what is in memory over there: sooner than the provider.
    void name(key).then((card) => {
      if (card && !player.card && player.target?.key === key) player.card = card;
    });
  }
  async function name(k: string): Promise<Card | undefined> {
    if (k.startsWith('c:')) return (await data.channel(k).warm())?.card;
    if (!/^[ms]:/.test(k)) return undefined;
    const page = await data.title(k.split('/')[0]!).warm();
    const e = page?.seasons?.flatMap((s) => s.episodes).find((x) => x.key === k);
    return page && (e ? { ...page.card, key: k, kind: 'episode', ...(e.name ? { sub: e.name } : {}) } : page.card);
  }
  // Surfing and the next episode change what this page is about. A closed question may send it back instead, also one
  // that was closed while this page was still on its way.
  let leaving = false;
  $effect(() => {
    const on = player.target?.key;
    if (player.back) {
      player.back = false;
      leaving = true;
      untrack(() => router.back());
    } else if (on && untrack(() => on !== key && router.match?.name === 'watch'))
      router.go(router.href('watch', { key: on }), { replace: true });
  });
  // Another address on the same page: Forward, or a link.
  let last = '';
  $effect(() => {
    const k = key;
    untrack(() => {
      if (last && k !== last && player.target?.key !== k) begin();
      last = k;
    });
  });
  $effect(() => {
    if (player.card) router.title = calledOf(player.card, session.prefs.clock24);
  });
  $effect(() => {
    if (player.changedAt < 0 || !player.previous || player.previous.key === player.card?.key || !player.session) {
      offer = undefined;
      return;
    }
    const wait = 6000 - (performance.now() - player.changedAt);
    if (wait <= 0 && !player.tune) return;
    offer = player.previous;
    const t = setTimeout(() => (offer = undefined), Math.max(wait, 6000));
    return () => clearTimeout(t);
  });

  /** Where they were before their place was moved a long way, offered while the picture settles; after that it is under More. */
  let earlier = $state(false);
  $effect(() => {
    if (!player.session?.before || player.tune) return;
    earlier = true;
    const t = setTimeout(() => (earlier = false), 12_000);
    return () => {
      clearTimeout(t);
      earlier = false;
    };
  });
  const was = $derived(
    player.session?.before &&
      beforeWords(player.session.before, session.screen?.name, clock.minute, session.prefs.clock24),
  );

  // ---- what follows a stretch of the past, the disk, and the second picture ----

  // A stretch of the archive is over: on into the next one, up to where live is. Once: a question it ran into, closed
  // without an answer, leaves it at its end.
  let went: typeof player.session;
  $effect(() => {
    const next = player.live?.after;
    if (player.status !== 'ended' || !next || upNext.shown || player.tune || player.session === went) return;
    went = player.session;
    untrack(() => void player.play(next.target, { how: 'still', card: player.card }));
  });
  $effect(() => {
    const say = player.live?.room;
    if (say) untrack(() => notices.say(say, { kind: 'warn', stay: 12_000 }));
  });

  // ---- when the controls are there ----

  /* What the player says or offers lies over the picture, which may have to be taller for it (the styles below). */
  $effect(() => {
    const root = document.documentElement;
    root.toggleAttribute('data-asks', stacked && (!!player.failure || player.status === 'ended' || upNext.shown));
    return () => root.removeAttribute('data-asks');
  });

  $effect(() => deck.hold('menu', !!menu.now));
  $effect(() => deck.hold('panel', stage.panel !== ''));
  $effect(() =>
    deck.hold('paused', player.status === 'paused' || player.status === 'failed' || player.status === 'idle'),
  );
  $effect(() => deck.hold('opening', player.tune?.how === 'card'));
  $effect(() => {
    if (up || !bottom?.contains(document.activeElement)) return;
    // What had the focus is going away: on a TV the picture takes it, elsewhere nothing needs it.
    if (remote) pane?.focus({ preventScroll: true });
    else (document.activeElement as HTMLElement).blur();
  });
  let atX = -1;
  let atY = -1;
  function moved(e: PointerEvent) {
    // The browser also reports a pointer that rests while the page under it changes.
    if (e.pointerType !== 'mouse' || (e.clientX === atX && e.clientY === atY)) return;
    const first = atX < 0;
    atX = e.clientX;
    atY = e.clientY;
    if (!first) deck.poke();
  }
  const holds = (why: string) => ({
    onpointerenter: (e: PointerEvent) => e.pointerType === 'mouse' && deck.hold(why, true),
    onpointerleave: () => deck.hold(why, false),
  });
  function wake() {
    deck.poke(6000);
    requestAnimationFrame(() => bottom && focusFirst(bottom));
  }

  // ---- keys ----

  /** The focus is on something that is there to be pressed: a remote's arrows move it. All of an upright phone's page is. */
  const inBar = () =>
    remote &&
    (stacked ||
      (deck.shown && !!bottom?.contains(document.activeElement)) ||
      !!document.activeElement?.closest('header, .next, .over, .ways, .actions, .facts'));
  const onLine = () => !!(document.activeElement as HTMLElement | null)?.closest('[role=slider]');
  /** An arrow sideways: moves the focus while the controls are open for a remote, and the picture otherwise. */
  function sideways(way: -1 | 1, repeat: boolean): void | false {
    if (inBar() && !onLine()) {
      deck.poke(6000);
      return false;
    }
    // Left is the channel list from the first moment, also while the controls still show what was tuned.
    if (remote && channel && player.atEdge && !onLine() && (way < 0 || !deck.shown)) {
      if (way < 0) stage.panel = 'strip';
      else wake();
      return;
    }
    if (!usable) return remote ? false : undefined;
    skipBy(player.step(way, repeat));
    if (!stacked) deck.poke();
  }
  function upDown(way: -1 | 1): void | false {
    if (inBar()) {
      deck.poke(6000);
      return false;
    }
    if (channel) return player.zap(way);
    if (remote) return wake();
    louder(way * 0.05);
  }
  function open(p: Panel) {
    if (player.session) stage.toggle(p);
  }
  function record() {
    if (!canRecord() || !bottom) return;
    deck.poke();
    const at = bottom.querySelector('[aria-label^="Record"]') ?? bottom;
    menu.open(recordMenu(running(recordings.data)), { at, title: 'Recording options' });
  }
  function star() {
    const c = player.card;
    if (!c || c.kind !== 'channel') return false;
    const on = !marks.fav(c);
    marks.setFavorite(c.key, on, c.title);
    if (on) stage.say({ kind: 'say', say: `Added ${c.title} to Favorites` });
  }
  function skipOrList() {
    if (skipTo) return void player.seek(skipTo.to);
    const c = player.card;
    if (!c || (c.kind !== 'film' && c.kind !== 'episode')) return false;
    const k = c.key.split('/')[0]!;
    marks.setListed(k, !marks.listed({ key: k, ...(c.listed ? { listed: true } : {}) }), c.title);
  }

  onMount(() => {
    begin();
    deck.poke(remote ? 6000 : undefined);
    const off = [
      keys.bind(
        'player',
        {
          toggle: playPause,
          skipBack: () => (skip(-1), deck.poke()),
          skipAhead: () => (skip(1), deck.poke()),
          nudgeBack: (p) => sideways(-1, p.repeat),
          nudgeAhead: (p) => sideways(1, p.repeat),
          up: () => upDown(1),
          down: () => upDown(-1),
          channelUp: () => (channel ? player.zap(1) : upNext.shown ? upNext.now() : player.playNext()),
          channelDown: () => (channel ? player.zap(-1) : player.playPrev()),
          channels: () =>
            channel ? stage.toggle('strip') : player.card?.kind === 'episode' ? open('episodes') : false,
          last: () => player.last(),
          mute: () => {
            player.toggleMute();
            stage.say({ kind: 'volume', level: player.muted ? 0 : player.volume });
          },
          fullscreen: () => void player.toggleFull(),
          pip: () => void player.togglePip(),
          captions: () => open('tracks'),
          audio: () => open('tracks'),
          quality: () => open('quality'),
          favorite: star,
          record,
          skip: skipOrList,
          next: () => (upNext.shown ? upNext.now() : player.playNext()),
          live: () => (live ? player.toLive() : false),
          info: () => void (stage.nerd = !stage.nerd),
        },
        PLAYER_KEYS,
      ),
      // Back takes away what lies over the picture before it leaves it.
      keys.bind('global', {
        back: () => {
          if (router.layers > 0) return false;
          if (upNext.refuse()) return;
          if (player.status === 'ended') return void player.stop(); // nothing goes on in the corner
          if (remote && !stacked && deck.shown && player.status === 'playing') return deck.hide();
          return false;
        },
      }),
    ];
    // Fingers belong to the player: no pull to refresh and no rubber band while it is open.
    const root = document.documentElement;
    root.style.overscrollBehavior = 'none';
    return () => {
      off.forEach((fn) => fn());
      if (player.status === 'ended') void player.stop(); // an ended picture has no business in the corner
      deck.stop();
      second.close(); // the small picture is here while this page is
      stage.panel = '';
      root.style.overscrollBehavior = '';
    };
  });
  // Stopped, from here or from anywhere else: there is nothing to show.
  $effect(() => {
    if (player.status === 'idle' && last && !starting.key)
      untrack(() => router.match?.name === 'watch' && router.back());
  });
  // The channel list takes the controls away, and the focus with them. Closed, it goes back to what it was opened from,
  // as it does after the sheets: noted before the controls have gone.
  let opener: HTMLElement | null = null;
  $effect.pre(() => {
    if (stage.panel === 'strip') return void (opener ??= document.activeElement as HTMLElement | null);
    const back = opener;
    opener = null;
    if (back)
      void tick().then(() => {
        const at = document.activeElement;
        if (back.isConnected && (!at || at === document.body)) back.focus({ preventScroll: true });
      });
  });
  // What had the focus is gone (the next episode was refused, trouble is over): OK has to reach something.
  $effect(() => {
    if (!remote || up || upNext.shown || player.failure || stage.panel) return;
    const t = setTimeout(() => document.activeElement === document.body && pane?.focus({ preventScroll: true }), 60);
    return () => clearTimeout(t);
  });
  $effect(() => {
    if (remote && !up && pane && !document.activeElement?.closest('[data-layer], .page')) focus(pane);
  });
</script>

<svelte:window
  onpointermove={moved}
  onkeydown={(e) => {
    if (e.key === 'Tab' && !stacked) deck.poke(6000);
  }}
/>

<div
  class={['page', { stacked, bare: !shown && !stage.panel, tv: look.tv, away }]}
  data-theme="dark"
  style:opacity={player.pull ? Math.max(0, 1 - player.pull / 260) : null}
>
  {#if remote && !stacked}<button
      bind:this={pane}
      type="button"
      class="pane"
      data-autofocus
      aria-label="{player.card?.title ?? 'Video'}. Press OK for the controls"
      onclick={wake}
    ></button>{/if}

  <header class={['top', { gone: !shown }]} inert={!shown} data-over-picture {...holds('top')}>
    <IconButton
      icon={stacked ? 'down' : 'back'}
      label={stacked ? 'Minimize player' : 'Back'}
      hint="Escape"
      kind="bare"
      onclick={() => router.back()}
    />
    <div class="what">
      {#if !stacked}<Titles />{/if}
    </div>
    <div class="right" data-nav="row">
      <Company />
      {#if player.other.kind}<IconButton
          icon={player.other.kind === 'airplay' ? 'airplay' : 'cast'}
          label={player.other.kind === 'airplay' ? 'AirPlay' : 'Cast to a TV'}
          kind="bare"
          pressed={player.other.on}
          onclick={() => void player.pickOther()}
        />{/if}
      {#if player.canPip && !look.tv && usable}<IconButton
          icon="pip"
          label="Picture in picture"
          hint="p"
          kind="bare"
          pressed={player.pip}
          onclick={() => void player.togglePip()}
        />{/if}
      {#if !stacked}<IconButton
          icon="info"
          label="Playback statistics"
          hint="i"
          kind="bare"
          pressed={stage.nerd}
          onclick={() => (stage.nerd = !stage.nerd)}
        />{/if}
      {#if stacked && player.canFull}<IconButton
          icon="full"
          label="Full screen"
          kind="bare"
          onclick={() => void player.toggleFull()}
        />{/if}
      {#if session.screen?.private || player.session?.private}<span class="t-label private">Private viewing</span>{/if}
      {#if look.tv || player.isFull}<span class="t-head num clock">
          {clockTime(clock.minute, session.prefs.clock24)}
        </span>{/if}
    </div>
  </header>

  {#if stage.nerd && !stacked}<div class="facts"><Facts /></div>{/if}

  <div class="over">
    <Flash />
    {#if !stacked}<Banner raised={up && stage.panel !== 'keep' && player.tune?.how !== 'card'} />
    {:else if player.zapping || player.tune?.how === 'strip'}
      <!-- The name is under the picture already; how long it takes is here. -->
      <span class="fill">
        <Bars since={player.tune?.since} full={/bytes|picture/.test(player.tune?.stage ?? '')} />
      </span>
    {/if}
    {#if skipTo && !stage.panel}
      <span class={['skip', { raised: up && !stacked }]} data-over-picture>
        <Button kind="over" icon="next" onclick={() => player.seek(skipTo.to)}>{skipTo.label}</Button>
      </span>
    {/if}
    {#if player.slip !== undefined && !stage.panel}
      <span class={['last', { raised: up && !stacked }]} data-over-picture>
        <Button kind="over" size="s" icon="back" onclick={player.regret}>Back to {place(player.slip)}</Button>
      </span>
    {:else if earlier && was && !skipTo && !stage.panel && player.status !== 'ended'}
      <span class={['last', { raised: up && !stacked }]} data-over-picture>
        <Button
          kind="over"
          size="s"
          icon="back"
          note={was.note}
          onclick={() => ((earlier = false), player.seek(player.session!.before!.pos))}
        >
          {was.label}
        </Button>
      </span>
    {/if}
    {#if offer && !player.zapping && !stage.panel}
      <span class={['last', { raised: up && !stacked, low: !player.tune }]} data-over-picture>
        <Button kind="over" size="s" icon="back" onclick={() => player.last()}>Back to {offer.title}</Button>
      </span>
    {/if}
  </div>

  <div class="over"><End /></div>
  {#if second.want}<div class="over">{#await small() then m}<m.default />{/await}</div>{/if}
  <NextUp raised={up && !stacked} />

  {#if stacked}
    <div class={['under', { stats: stage.nerd }]}>
      <div class="lead"><Titles roomy /></div>
      <div class={{ idle: !usable }} inert={!usable}><Timeline under /></div>
      <div inert={!player.session}><Buttons part="transport" block /></div>
      <Buttons part="tools" block />
      {#if stage.nerd}
        <div class="facts"><Facts /></div>
      {:else if channel}
        {#await strip() then m}<m.default inline />{/await}
      {:else if player.card?.kind === 'episode'}
        <div class="list">{#await list() then m}<m.default />{/await}</div>
      {/if}
    </div>
  {:else}
    <footer
      bind:this={bottom}
      data-over-picture
      class={['bottom', { gone: noFoot }]}
      inert={noFoot}
      {...holds('bottom')}
      onfocusin={(e) => {
        const el = (e.target as HTMLElement).closest('button[aria-label]');
        unname?.();
        if (!el) return void (focused = { say: '', x: 0 });
        const r = el.getBoundingClientRect();
        unname = named(el, (say) => (focused = { say, x: r.left + r.width / 2 }));
      }}
      onfocusout={() => {
        unname?.();
        focused = { say: '', x: 0 };
      }}
    >
      {#if player.tune?.how !== 'card' && !player.failure?.opening}
        <div class={{ idle: !usable }} inert={!usable}><Timeline /></div>
      {/if}
      <div class="rows">
        <Buttons part="transport" />
        <Buttons part="tools" />
        {#if remote && focused.say}<p class="t-label word" aria-hidden="true" style:left="{focused.x}px">
            {focused.say}
          </p>{/if}
      </div>
    </footer>
  {/if}

  {#if stage.panel === 'strip' && !stacked}
    <button type="button" class="aside" tabindex="-1" aria-label="Close channel list" onclick={() => (stage.panel = '')}
    ></button>
    {#await strip() then m}<m.default />{/await}
  {/if}
  {#each asked as p (p)}
    {#if p !== 'keep' || stage.panel === 'keep'}{#await PANELS[p]!() then m}<m.default />{/await}{/if}
  {/each}
</div>

<style>
  .page {
    position: fixed;
    inset: 0;
    color: var(--over-ink);
    pointer-events: none;
    overflow: hidden;
  }
  .bare:not(.tv) {
    cursor: none;
  }
  .pane {
    position: absolute;
    inset: 0;
    outline: none !important;
    pointer-events: none;
  }

  .top,
  .bottom {
    position: absolute;
    inset-inline: 0;
    z-index: 2;
    pointer-events: auto;
    transition:
      opacity var(--calm) linear,
      transform var(--calm) var(--ease);
  }
  .top {
    top: 0;
    display: flex;
    align-items: center;
    gap: var(--s12);
    padding: calc(var(--s16) + env(safe-area-inset-top, 0px)) calc(var(--s24) + env(safe-area-inset-right, 0px))
      var(--s48) calc(var(--s16) + env(safe-area-inset-left, 0px));
    background: linear-gradient(to bottom, var(--over), var(--over-soft) 50%, var(--over-clear));
  }
  .bottom {
    bottom: 0;
    display: grid;
    /* No wider than the window: large text would stretch the bar with the buttons under it. */
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    padding: var(--s72) calc(var(--s24) + env(safe-area-inset-right, 0px))
      calc(var(--s16) + env(safe-area-inset-bottom, 0px)) calc(var(--s24) + env(safe-area-inset-left, 0px));
    background: linear-gradient(to top, var(--over), var(--over-soft) 55%, var(--over-clear));
  }
  /* The shade is not something to press: a click on it is a click on the picture. */
  .top,
  .bottom {
    pointer-events: none;
  }
  .top > :global(*),
  .bottom > :global(*) {
    pointer-events: auto;
  }
  .gone {
    opacity: 0;
    visibility: hidden;
    transition:
      opacity var(--calm) linear,
      transform var(--calm) var(--ease),
      visibility 0s var(--calm);
  }
  .top.gone {
    transform: translateY(-0.5rem);
  }
  .bottom.gone {
    transform: translateY(0.5rem);
  }
  .what {
    flex: 1;
    min-width: 0;
    display: flex;
    pointer-events: none;
  }
  .what > :global(*) {
    pointer-events: auto;
  }
  .right,
  .rows {
    display: flex;
    align-items: center;
    gap: var(--s4);
  }
  .right :global(.ib:hover) {
    background: var(--over-far);
  }
  .clock {
    margin-left: var(--s8);
  }
  .private {
    align-self: center;
    padding: 0 var(--s8);
    border-radius: var(--cell);
    box-shadow: inset 0 0 0 1px var(--line-2);
    white-space: nowrap;
  }
  .rows {
    justify-content: space-between;
    gap: var(--s16);
  }
  .idle {
    opacity: 0.35;
  }
  .facts {
    position: absolute;
    top: calc(4.75rem + env(safe-area-inset-top, 0px));
    /* Over the bar and not on it, however large the text: what does not fit scrolls. */
    max-height: calc(100% - 11.25rem);
    overflow-y: auto;
    pointer-events: auto;
    right: calc(var(--s24) + env(safe-area-inset-right, 0px));
    z-index: 3;
  }
  .over {
    position: absolute;
    inset: 0;
  }
  .over > :global(*) {
    pointer-events: none;
  }
  /* Hidden and not taken away: a second video goes on under the question. */
  .away > :global(:not(header, .under, .pane)),
  .away > .under > :global(:not(.lead)),
  .away .right > :global(:not(.clock)) {
    visibility: hidden;
  }
  .skip,
  .last {
    position: absolute;
    z-index: 3;
    bottom: calc(var(--s24) + env(safe-area-inset-bottom, 0px));
    transition: transform var(--calm) var(--ease);
    animation: in var(--calm) var(--ease);
  }
  .skip > :global(*),
  .last > :global(*) {
    pointer-events: auto;
  }
  .skip {
    right: calc(var(--s24) + env(safe-area-inset-right, 0px));
  }
  .last {
    right: calc(var(--s24) + env(safe-area-inset-right, 0px));
    max-width: min(18rem, 40vw);
  }
  .skip.raised,
  .last.raised {
    transform: translateY(-6.5rem);
  }
  .aside {
    position: absolute;
    inset: 0;
    z-index: 3;
    pointer-events: auto;
    cursor: default;
    background: linear-gradient(to right, var(--over) 20rem, var(--over-clear) 60%);
    animation: fade var(--calm) linear;
  }
  @keyframes in {
    from {
      opacity: 0;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }

  .tv .top {
    padding: 1.8334rem 2.6667rem var(--s48);
  }
  .tv .bottom {
    padding: var(--s72) 2.6667rem 3.25rem;
  }
  .rows {
    position: relative;
    flex-wrap: wrap;
  }
  .rows > :global(.tools) {
    margin-left: auto;
  }
  /* A desktop's window with large text: the buttons give up some width, so that they keep to one row under the bar. */
  @media (min-width: 1000px) and (max-width: 50rem) {
    .rows,
    .rows > :global(*) {
      gap: 0;
    }
    .rows :global(.ib) {
      width: min(var(--control), 4.4vw);
      height: min(var(--control), 4.4vw);
    }
    .rows :global(.ib.l) {
      width: min(calc(var(--control) + 0.75rem), 5.4vw);
      height: min(calc(var(--control) + 0.75rem), 5.4vw);
    }
    .rows :global(svg) {
      max-width: 100%;
    }
  }
  .word {
    position: fixed;
    bottom: 1.25rem;
    white-space: nowrap;
    transform: translateX(-50%);
  }
  .tv .facts {
    top: 6rem;
    right: 2.6667rem;
  }
  .tv .skip,
  .tv .last {
    right: 2.6667rem;
    bottom: 1.8334rem;
  }
  .tv .skip.raised,
  .tv .last.raised {
    transform: translateY(-8.5rem);
  }
  /* A way back or a skip, raised over the controls, stands where the second video's lower right corner is: while one is
     offered, that video is in the upper right. */
  .page:not(.stacked) .over:has(.last, .skip) ~ .over > :global(.second.c2) {
    top: 5rem;
    bottom: auto;
  }

  /* A phone held upright: a bar, the picture, and the rest of the room for everything else. */
  .stacked {
    display: flex;
    flex-direction: column;
    --pic: var(--pic-asks, 56.25vw);
  }
  .stacked .top {
    position: static;
    flex: none;
    height: calc(3.25rem + env(safe-area-inset-top, 0px));
    padding: env(safe-area-inset-top, 0px) var(--s8) 0;
    background: var(--glass-0);
    pointer-events: auto;
  }
  .stacked .over {
    top: calc(3.25rem + env(safe-area-inset-top, 0px));
    bottom: auto;
    height: var(--pic);
  }
  .stacked .skip,
  .stacked .last {
    right: var(--s8);
    bottom: var(--s8);
  }
  .fill {
    position: absolute;
    left: var(--s16);
    bottom: var(--s16);
  }
  .under {
    display: flex;
    flex-direction: column;
    flex: 1;
    gap: var(--s12);
    min-height: 0;
    margin-top: var(--pic);
    padding-top: var(--s16);
    background: var(--glass-0);
    color: var(--ink-1);
    pointer-events: auto;
    touch-action: manipulation;
  }
  .under > :global(:not(.strip)) {
    flex: none;
    padding-inline: var(--s16);
  }
  .under > .list {
    --gutter: var(--s16);
    flex: 1;
    min-height: 0;
    padding-top: var(--s4);
    padding-bottom: calc(var(--s16) + env(safe-area-inset-bottom, 0px));
    overflow: auto;
    overscroll-behavior: contain;
    box-shadow: 0 -1px var(--line-1);
  }
  .under > :global(.strip) {
    box-shadow: 0 -1px var(--line-1);
    padding-top: var(--s12);
  }
  /* A desktop's window with large text: the way back stands under the top bar, not on what the banner says below. */
  @media (min-width: 1000px) and (max-width: 60rem) {
    .last {
      top: 7rem;
      bottom: auto;
    }
    .last.raised {
      transform: none;
    }
  }
  /* Large text on a narrow phone: the way back takes the picture's width. */
  @media (max-width: 19rem) {
    .stacked .last {
      max-width: calc(100% - 2 * var(--s8));
    }
  }
  /* Large text on a narrow phone: its words and buttons are taller than a picture 16 to 9, and lay on the bar above. */
  @media (max-width: 19rem) {
    :global(:root[data-asks]) {
      --pic-asks: min(70vh, max(56.25vw, 22rem));
    }
  }
  /* Where the title and the buttons take more than the screen has left, at large text, the lower half scrolls. */
  .under {
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  /* Narrow or short in the text's size: the list keeps room for a row, and the page scrolls to it. */
  @media (max-width: 19rem), (max-height: 44rem) {
    .under > :global(.strip),
    .under > .list {
      min-height: 9rem;
    }
  }
  @media (max-width: 19rem) {
    .stacked .top {
      gap: var(--s4);
    }
    .stacked .top :global(.ib) {
      width: min(var(--control), 17vw);
      height: min(var(--control), 17vw);
    }
    .private {
      white-space: normal;
    }
  }
  /*
   * Playback statistics have the room of the list until they are closed: laid over the page they took the title and the
   * buttons with it. What does not fit scrolls, on a short screen the whole lower half.
   */
  .under.stats {
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  .under > .facts {
    position: static;
    flex: 1;
    max-height: none;
    min-height: 9rem;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding-inline: var(--s8);
    padding-bottom: calc(var(--s8) + env(safe-area-inset-bottom, 0px));
  }
  .under > .facts > :global(aside) {
    width: 100%;
    max-width: none;
    background: var(--glass-1);
  }
  /* Two columns on a tablet; a row is not split between them. */
  .under > .facts :global(dl) {
    columns: 19rem;
  }
  .under > .facts :global(dl > div) {
    break-inside: avoid;
  }
</style>
