<script lang="ts">
  import { part } from '../lib/part';
  import { onMount, untrack } from 'svelte';
  import { events, invalidate, session, type Command } from '../lib/api';
  import '../lib/api/tabs'; // a tab that only shows things hears of the others' writes too
  import { play, playerLoaded } from '../lib/actions';
  import { keys } from '../lib/focus';
  import '../lib/focus/hand-on';
  import { look } from '../lib/look.svelte';
  import * as playing from '../lib/player';
  import { takeLeft } from '../lib/player/memory';
  import { afterFrame } from '../lib/quiet';
  import { router } from '../router';
  import Numbers from '../watch/Numbers.svelte';
  import { stage } from '../watch/stage.svelte';
  import MiniPlayer from './MiniPlayer.svelte';
  import VideoHost from './VideoHost.svelte';

  // Everything of the frame that needs the player: its own chunk, loaded once the first screen has settled or something is played.
  const { player } = playing;
  /** `told` obeys another screen: some of that may have come before this was here. */
  let { onready }: { onready: (told: (c: Command) => void) => void } = $props();
  const conflict = () => import('./ConflictSheet.svelte');
  let asked = $state(false);
  $effect(() => {
    if (player.conflict) asked = true;
  });

  // The picture takes the window in the moment of the press, not when the page under it has loaded.
  $effect.pre(() => {
    player.atPlayer = player.entering || router.going === 'watch' || (router.match?.name === 'watch' && !router.going);
  });
  const docked = $derived(player.view === 'slot' && look.frame === 'phone' && !player.docked);
  /** What sits at the foot of the window, so questions and notices stand above it. */
  const foot = $derived(
    docked
      ? 'var(--dock-h)'
      : player.view === 'full' && !stage.stacked
        ? stage.deck.shown
          ? '6.5rem'
          : '0.5rem'
        : '0rem',
  );
  // A change on the root is a new style for everything on the page: not in the frame that answers a press.
  $effect(() => {
    if (!player.entering) document.documentElement.style.setProperty('--dock', foot);
  });
  $effect(() => {
    document.documentElement.toggleAttribute('data-picture', player.view === 'full' && !stage.stacked);
  });
  // The channel list lies over the left of the picture: notices stand beside it, not on its filter.
  $effect(() => {
    document.documentElement.toggleAttribute('data-strip', player.view === 'full' && stage.panel === 'strip');
  });
  // No tabs under a page that has none.
  $effect(() => {
    if (player.view !== 'full' || player.entering) return;
    document.documentElement.style.setProperty('--tabs', '0rem');
    return () => document.documentElement.style.removeProperty('--tabs');
  });
  // The lock screen follows the guide: the channel stays, what is on changes.
  $effect(() => {
    if (player.program?.t) player.describe();
  });

  // Another person took the screen: what played was the one before's, and the server has ended it.
  let person = session.profile?.id;
  $effect(() => {
    const now = session.profile?.id;
    if (now === person) return;
    person = now;
    untrack(() => player.on && void player.stop());
  });

  function told(c: Command) {
    if (c.do === 'play' && c.target) play(c.target, undefined, undefined, { sent: true });
    else if (c.do === 'play') player.resume();
    else if (c.do === 'pause') player.pause();
    else if (c.do === 'toggle') player.toggle();
    else if (c.do === 'stop') void player.stop();
    else if (c.do === 'seek' && c.value !== undefined) player.seek(c.value);
    else if (c.do === 'volume' && c.value !== undefined) player.setVolume(c.value);
    else if (c.do === 'key' && c.key) keys.press(c.key);
  }

  onMount(() => {
    playerLoaded(playing);
    const soon = setTimeout(() => void conflict().catch(() => undefined), 3000); // asked for again when it is needed
    // The small picture was on when the page was reloaded: so it is again. The big one is brought back by its own page.
    const left = takeLeft();
    if (left && !player.on && router.match?.name !== 'watch' && router.going !== 'watch') player.restore(left);
    const off = [
      events.on('command', told),
      events.on('changed', (c) => {
        if (c.what === 'favorites' || c.what === 'lists' || c.what === 'hidden') player.channels.refresh();
        if (c.what === 'recordings') invalidate('recordings');
      }),
      events.on('catalog', () => player.channels.refresh()),
      keys.bind('global', {
        back: () => {
          if (!player.entering) return false;
          // The picture is here before its page: that one is left as soon as it has come.
          afterFrame(() => afterFrame(() => router.match?.name === 'watch' && router.back()));
        },
        openPlayer: () => {
          if (!player.target || player.atPlayer) return false;
          router.go(router.href('watch', { key: player.target.key }));
        },
        mediaToggle: () => (player.on ? player.toggle() : false),
        mediaStop: () => (player.on ? void player.stop() : false),
      }),
    ];
    onready(told);
    return () => {
      clearTimeout(soon);
      off.forEach((fn) => fn());
    };
  });
</script>

{#if player.view === 'slot' && !player.conflict && !player.docked}<MiniPlayer />{/if}
<VideoHost />
<Numbers />
{#if asked}{#await part(conflict, () => void (asked = false)) then m}<m.default />{/await}{/if}
