<script lang="ts">
  import { onMount } from 'svelte';
  import { menusLater } from '../lib/actions';
  import { again } from '../lib/again';
  import { house, invalidate, notices, session, wire, events, type Command } from '../lib/api';
  import { currentFocusKey, settleFocus, watchFocus } from '../lib/focus/engine';
  import { keys } from '../lib/focus';
  import { leftTheField } from '../lib/focus/back';
  import { lists } from '../lib/lists.svelte';
  import { look } from '../lib/look.svelte';
  import { finder } from '../lib/search/finder.svelte';
  import { Button, EmptyState } from '../lib/ui';
  import { bindMenus, menu } from '../lib/ui/menu.svelte';
  import NoticeHost from '../lib/ui/NoticeHost.svelte';
  import { tips } from '../lib/ui/tip.svelte';
  import { loadLatest } from '../lib/update';
  import { afterFrame, whenQuiet } from '../lib/quiet';
  import { router } from '../router';
  import { routes } from '../routes';
  import Bar from './Bar.svelte';
  import SearchLayer from './SearchLayer.svelte';

  let sheet = $state<'house' | 'person' | 'help' | undefined>();
  // Sheets, menus and tooltips load when they are first wanted, or once the first screen has long settled.
  const parts = {
    house: () => import('./HouseSheet.svelte'),
    person: () => import('./PersonSheet.svelte'),
    help: () => import('./HelpSheet.svelte'),
    player: () => import('./PlayerParts.svelte'),
    prompt: () => import('./PromptHost.svelte'),
    menu: () => import('../lib/ui/MenuHost.svelte'),
    offers: menusLater, // what the menus of the first screen offer
    tips: () => import('../lib/ui/TipHost.svelte'),
    lists: () => import('./ListSheet.svelte'),
    search: () => import('../routes/search/SearchPanel.svelte'),
    letters: () => import('../routes/search/LetterPad.svelte'),
  };
  let wanted = $state<Record<string, boolean>>({});
  /** Said for a part that did not come, with the way out for a browser that will not ask for it again. */
  function missed() {
    notices.say('The connection dropped, or a new version just arrived.', {
      kind: 'warn',
      action: { label: 'Load it again', run: () => void loadLatest() },
    });
  }
  /**
   * A part for the screen. One that does not come is let go of, so that the next press asks for it again, and that it did
   * not come is said: held on to, what was pressed did nothing until the page was reloaded.
   */
  function come<M>(name: keyof typeof parts, load: () => Promise<M>): Promise<M> {
    return again(load).catch((err: unknown) => {
      console.warn(name, err);
      wanted[name] = false;
      if (sheet === name) sheet = undefined;
      if (name === 'menu') {
        menu.close();
        menu.asked = false;
      }
      // What was asked of the list sheet goes with it: kept, it opened by itself at the next change the effect below read.
      if (name === 'lists') lists.adding = lists.naming = undefined;
      if (name === 'player' && early) early = { digits: '', commands: [] }; // what was typed then is stale later
      if (name !== 'tips') missed(); // a hint that did not come is no loss
      return new Promise<never>(() => {}); // its block is gone with `wanted`
    });
  }
  $effect(() => {
    if (sheet) wanted[sheet] = true;
    if (menu.now || menu.asked) wanted.menu = true;
    if (tips.now) wanted.tips = true;
    if (lists.adding || lists.naming) wanted.lists = true;
    if (house.prompts.length) wanted.prompt = true;
    if (router.match?.name === 'watch' || router.going === 'watch') wanted.player = true;
  });

  /** What was asked of the player before its part is here. It brings that part at once, and is done when it has come. */
  let early: { digits: string; commands: Command[] } | undefined = { digits: '', commands: [] };
  function playerCame(told: (c: Command) => void) {
    const was = early;
    early = undefined;
    was?.commands.forEach(told);
    for (const d of was?.digits ?? '') keys.press(d);
  }
  /** Something was playing when this page was reloaded (player/memory.ts). */
  function wasPlaying() {
    try {
      return !!sessionStorage.getItem('tl-left');
    } catch {
      return false; // storage is blocked here: nothing was kept in it
    }
  }

  /**
   * A page that could not be drawn. When it is the player's, what plays is stopped as well: one thing on screen says what went
   * wrong and leads out of it, and no picture goes on behind it with an error of its own.
   */
  function broke(err: unknown) {
    console.error(err);
    // Loaded here and not above: the player is no part of the first script (scripts/size.mjs).
    if (router.match?.name === 'watch') void import('../lib/player').then((m) => m.player.stop());
  }

  const Page = $derived(router.page);
  const bare = $derived(router.match?.def.bare ?? false);

  // Bound while the frame is made, before its page is: what was bound last is asked first, and the page knows better what Back means there.
  const off: (() => void)[] = [
    bindMenus(),
    keys.bind('global', {
      search: () => finder.show(),
      help: () => void (sheet = 'help'),
      house: () => void (sheet = 'house'),
      digit: (p) => {
        if (!early) return false;
        early.digits += p.digit;
        wanted.player = true;
      },
      goGuide: () => router.go(router.href('guide')),
      back: () => {
        if (leftTheField(document.activeElement, router.layers, look.remote)) return;
        if (router.layers === 0 && (router.going ?? router.match?.name) === 'home') return false;
        router.back();
      },
    }),
  ];

  onMount(() => {
    router.focusKey = currentFocusKey;
    router.focusBack = settleFocus;
    off.push(
      wire(),
      watchFocus(),
      keys.start(),
      events.on('back', () => invalidate('home')),
      events.on('command', (c) => {
        if (early?.commands.push(c)) wanted.player = true;
      }),
    );
    off.push(afterFrame(() => wasPlaying() && (wanted.player = true)));
    // The player first, because it is what a press most often asks for.
    const player = [parts.player, routes.watch.load, () => Promise.resolve((wanted.player = true))];
    off.push(
      whenQuiet(look.lean ? player : [...player, routes.guide.load, ...Object.values(parts), routes.movies.load]),
    );
    return () => off.forEach((fn) => fn());
  });

  $effect(() => {
    const name = router.title || 'Tallylamp';
    document.title = name === 'Home' || name === 'Tallylamp' ? 'Tallylamp' : `${name} - Tallylamp`;
  });
  let told = false;
  $effect(() => {
    if (!session.outdated || told) return;
    told = true;
    notices.say('A new version of Tallylamp is ready.', {
      stay: 0,
      action: { label: 'Update', run: () => void loadLatest() },
    });
  });
</script>

{#if !look.remote}<a
    class="skip t-label"
    href="#main"
    onclick={(e) => (e.preventDefault(), document.querySelector('main')?.focus())}
  >
    Skip to content
  </a>{/if}
{#if !bare}<Bar onhouse={() => (sheet = 'house')} onperson={() => (sheet = 'person')} />{/if}

{#if !events.up || (session.problem && session.boot)}
  <p class="lost t-label" role="status">Can't reach Tallylamp. Showing the last saved view and trying again.</p>
{/if}

<main class={{ bare }} id="main" tabindex="-1">
  {#if router.problem}
    <EmptyState
      title="This page couldn't load"
      say="The connection dropped, or Tallylamp was just updated."
      icon="refresh"
    >
      <Button kind="primary" onclick={() => void loadLatest()}>Reload</Button>
    </EmptyState>
  {:else if Page}
    {#key router.entryId}
      <svelte:boundary onerror={broke}>
        <Page />
        {#snippet failed(_err, reset)}
          <div class="broke">
            <EmptyState title="This page couldn't load" say="Try again, or go to Home." icon="warn">
              <Button kind="primary" onclick={reset}>Try again</Button>
              <Button onclick={() => router.go(router.href('home'))}>Go to Home</Button>
            </EmptyState>
          </div>
        {/snippet}
      </svelte:boundary>
    {/key}
  {/if}
</main>

{#if wanted.house}{#await come('house', parts.house) then m}<m.default
      bind:open={() => sheet === 'house', (v) => !v && sheet === 'house' && (sheet = undefined)}
    />{/await}{/if}
{#if wanted.person}{#await come('person', parts.person) then m}<m.default
      bind:open={() => sheet === 'person', (v) => !v && sheet === 'person' && (sheet = undefined)}
      onhelp={() => setTimeout(() => (sheet = 'help'), 0)}
    />{/await}{/if}
{#if wanted.help}{#await come('help', parts.help) then m}<m.default
      bind:open={() => sheet === 'help', (v) => !v && sheet === 'help' && (sheet = undefined)}
    />{/await}{/if}
{#if wanted.player}{#await come('player', parts.player) then m}<m.default onready={playerCame} />{/await}{/if}

{#if wanted.prompt}{#await come('prompt', parts.prompt) then m}<m.default />{/await}{/if}
{#if wanted.lists}{#await come('lists', parts.lists) then m}<m.default />{/await}{/if}
{#if wanted.menu}{#await come('menu', parts.menu) then m}<m.default />{/await}{/if}
<SearchLayer {missed} />
<NoticeHost />
{#if wanted.tips}{#await come('tips', parts.tips) then m}<m.default />{/await}{/if}

<style>
  .skip {
    position: fixed;
    top: var(--s8);
    left: var(--s8);
    z-index: 100;
    padding: var(--s8) var(--s16);
    border-radius: var(--round);
    background: var(--ink-1);
    color: var(--on-ink);
    transform: translateY(-200%);
  }
  .skip:focus {
    transform: none;
  }
  main {
    display: block;
    min-height: calc(100vh - var(--bar));
    padding: var(--s16) var(--gutter) calc(var(--s48) + var(--tabs) + var(--dock) + var(--corner, 0px));
    outline: none;
  }
  /* The player's page lets presses through to the picture under it; what says that it broke takes them. */
  .broke {
    pointer-events: auto;
  }
  .bare {
    position: relative;
    z-index: 2;
    min-height: 100vh;
    padding: 0;
    pointer-events: none; /* the picture under it takes them; what the page draws takes them back */
  }
  :global([data-tv]) main:not(.bare) {
    padding-bottom: 30vh; /* the last row can still sit in the middle of the picture */
  }
  .lost {
    margin: 0 var(--gutter);
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
  }
</style>
