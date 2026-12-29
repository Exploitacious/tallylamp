<script lang="ts">
  import { untrack } from 'svelte';
  import { api, ApiError, notices, session as person, type Session } from '../../lib/api';
  import { able } from '../../lib/api/able';
  import { calledOf } from '../../lib/format/words';
  import { player } from '../../lib/player';
  import { nativeEngine, type Engine, type EngineEvents } from '../../lib/player/engine';
  import { IconButton } from '../../lib/ui';
  import { second } from './second.svelte';

  /**
   * The small picture. It has a session of its own that stands beside the player's, with its own beats; the server makes sure
   * that it never takes the line from anybody.
   */
  const want = $derived(second.want);
  let video = $state<HTMLVideoElement>();
  let session = $state.raw<Session>();
  let waiting = $state(true);

  function gone(say: string) {
    notices.say(say, { kind: 'warn' });
    second.close();
  }

  $effect(() => {
    const what = want;
    const el = video;
    if (!what || !el) return;
    let engine: Engine | undefined;
    let mine: Session | undefined;
    let over = false;
    let seq = 0;
    let at = 0;
    let beats: ReturnType<typeof setInterval> | undefined;
    const beat = async () => {
      if (!mine) return;
      const pos = mine.live ? (engine?.wall(el.currentTime) ?? Date.now() / 1000) : el.currentTime;
      const played = Math.max(0, el.currentTime - at);
      at = el.currentTime;
      try {
        const r = await api.beat(mine.id, {
          seq: ++seq,
          pos,
          state: el.paused ? 'paused' : 'playing',
          played: Math.min(played, 10),
          ahead: 0,
          drops: 0,
        });
        if (!r.ok && !over) gone(r.stopped?.title ?? 'The second video ended.');
      } catch (err) {
        if (!(err instanceof ApiError)) throw err; // the house is away for a moment: the next beat says
      }
    };
    const nothing: EngineEvents = {
      audio: () => undefined,
      text: () => undefined,
      textFailed: () => undefined,
      flow: () => undefined,
      grew: () => undefined,
      dead: () => !over && gone("The second video won't play on this device."),
    };
    const open = async () => {
      const caps = await (await able()).caps();
      const main = untrack(() => player.session?.id);
      if (!main) return second.close();
      const s = await api.play({ target: what.target, caps, quality: 'auto', beside: main });
      if (over) return api.stop(s.id);
      mine = s;
      session = s;
      if (s.mode === 'file' || caps.nativeHls) engine = nativeEngine(el, s, nothing);
      else {
        const { hlsEngine } = await import('../../lib/player/hls');
        if (over) return;
        engine = hlsEngine(el, s, nothing);
      }
      el.addEventListener(
        'loadedmetadata',
        () => {
          if (!s.live && s.start > 0) el.currentTime = s.start;
          void el.play().catch(() => undefined); // it is silent, so the browser lets it
        },
        { once: true },
      );
      el.addEventListener('playing', () => (waiting = false), { once: true });
      beats = setInterval(() => void beat(), 5000);
    };
    waiting = true;
    open().catch((err: unknown) => {
      if (over) return;
      notices.fail(err); // why it can't stand here, in the server's words
      second.close();
    });
    return () => {
      over = true;
      clearInterval(beats);
      engine?.destroy();
      session = undefined;
      if (mine) void api.stop(mine.id).catch(() => undefined); // it would end by itself
    };
  });

  // One picture has the sound.
  let hushed = false;
  $effect(() => {
    const here = second.sound;
    untrack(() => {
      if (here && !player.muted) {
        player.toggleMute();
        hushed = true;
      } else if (!here && hushed) {
        if (player.muted) player.toggleMute();
        hushed = false;
      }
    });
  });
  $effect(() => () => {
    if (hushed && player.muted) player.toggleMute();
  });

  /**
   * The small one takes the whole screen: it is played as any press, and this one goes once it is there. Not before: a
   * question it runs into (a PIN) may be closed without an answer, and then this one is still here.
   */
  let taking = false;
  function swap() {
    if (!want) return;
    taking = true;
    void player.play(want.target, { card: want.card });
  }
  $effect(() => {
    const on = player.session?.key;
    untrack(() => taking && on === want?.target.key && ((taking = false), second.close()));
  });
</script>

{#if want}
  <section
    class={['second', `c${second.corner}`, { big: second.big }]}
    aria-label="Second video: {calledOf(want.card, person.prefs.clock24)}"
    data-over-picture
  >
    <video bind:this={video} playsinline muted={!second.sound} disableremoteplayback></video>
    {#if waiting}<p class="t-label word">{calledOf(want.card, person.prefs.clock24)}</p>{/if}
    <div class="bar" data-nav="row">
      <IconButton
        icon={second.sound ? 'volume' : 'mute'}
        label={second.sound ? 'Move audio back to the main video' : 'Listen to this video'}
        kind="bare"
        size="s"
        onclick={() => (second.sound = !second.sound)}
      />
      <IconButton
        icon={second.big ? 'dock' : 'expand'}
        label={second.big ? 'Make the video smaller' : 'Make the video larger'}
        kind="bare"
        size="s"
        onclick={() => (second.big = !second.big)}
      />
      <IconButton
        class="move"
        icon="grip"
        label="Move to another corner"
        kind="bare"
        size="s"
        onclick={() => (second.corner = (second.corner + 1) % 4)}
      />
      <IconButton icon="full" label="Full screen" kind="bare" size="s" disabled={!session} onclick={swap} />
      <IconButton icon="close" label="Close second video" kind="bare" size="s" onclick={() => second.close()} />
    </div>
  </section>
{/if}

<style>
  .second {
    position: absolute;
    z-index: 4;
    width: clamp(12rem, 28%, 26rem);
    aspect-ratio: 16 / 9;
    overflow: hidden;
    border-radius: var(--round);
    background: var(--video);
    box-shadow: 0 0 0 1px var(--line-2);
    pointer-events: auto !important;
  }
  .big {
    width: clamp(16rem, 46%, 48rem);
  }
  .c0 {
    top: 5rem;
    left: var(--s16);
  }
  .c1 {
    top: 5rem;
    right: var(--s16);
  }
  .c2 {
    bottom: 9rem;
    right: var(--s16);
  }
  .c3 {
    bottom: 9rem;
    left: var(--s16);
  }
  /* A phone held upright: inside the picture, which is all the room there is. */
  :global(.stacked) .second {
    width: 56%;
  }
  :global(.stacked) .second .bar :global(.move) {
    display: none;
  }
  :global(.stacked) .c0,
  :global(.stacked) .c1 {
    top: var(--s4);
  }
  :global(.stacked) .c2,
  :global(.stacked) .c3 {
    bottom: var(--s4);
  }
  video {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .word {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    padding: var(--s8);
    color: var(--over-ink);
    text-align: center;
  }
  .bar {
    position: absolute;
    inset: auto 0 0;
    display: flex;
    justify-content: center;
    padding: var(--s4) 0 0;
    background: linear-gradient(to top, var(--over), var(--over-clear));
    color: var(--over-ink);
  }
</style>
