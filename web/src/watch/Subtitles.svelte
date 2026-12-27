<script lang="ts">
  import { session } from '../lib/api';
  import { player } from '../lib/player';
  import { cuesAt, sameLines, type Line } from '../lib/player/cues';

  interface Props {
    /** Raised above what lies along the bottom of the picture while it is there, in px. */
    lift: number;
    video: HTMLVideoElement | undefined;
  }
  let { lift, video }: Props = $props();

  let lines = $state.raw<Line[]>([]);
  const track = $derived(player.pip ? undefined : player.textTrack);

  // Looked up often enough that a word is never noticeably late, and only while there is a track to read.
  $effect(() => {
    const t = track;
    const v = video;
    const delay = player.textDelay;
    if (!t || !v) {
      lines = [];
      return;
    }
    const read = () => {
      const now = cuesAt(t, v.currentTime - delay);
      if (!sameLines(now, lines)) lines = now;
    };
    read();
    const timer = setInterval(read, 60);
    return () => clearInterval(timer);
  });
  const top = $derived(lines.filter((l) => l.top));
  const bottom = $derived(lines.filter((l) => !l.top));

  /** The browser's own reading of the cue: italics and line breaks, and nothing else a provider might write in there. */
  const words = (l: Line) => (el: HTMLElement) => {
    el.replaceChildren(l.cue.getCueAsHTML());
  };
</script>

{#snippet group(list: Line[])}
  {#each list as l (l.cue)}<p><span dir="auto" {@attach words(l)}></span></p>{/each}
{/snippet}

{#if lines.length}
  <div
    class={['subs', session.prefs.subtitleBack || 'box']}
    style:--size={(session.prefs.subtitleSize || 100) / 100}
    style:--lift="{lift}px"
    aria-hidden="true"
  >
    <div class="top">{@render group(top)}</div>
    <div class="bottom">{@render group(bottom)}</div>
  </div>
{/if}

<style>
  /* The size follows the picture, so it reads the same in the corner, on a phone and across the room. */
  .subs {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    padding: 4cqh 6cqw 5cqh;
    container-type: size;
    pointer-events: none;
    color: var(--over-ink);
    text-align: center;
  }
  .bottom {
    transform: translateY(calc(-1 * var(--lift)));
    transition: transform var(--calm) var(--ease);
  }
  p {
    margin-top: 0.15em;
    font-size: 1.25rem; /* tokens-ok: for browsers without container units */
    /* The person's own size, of this picture, and never under the smallest text: smaller cannot be read at all. */
    font-size: max(0.8125rem, clamp(0.8125rem, 5.4cqh, 4.6cqw) * var(--size)); /* tokens-ok */
    line-height: 1.28;
    font-weight: var(--t-label-wt);
    text-wrap: balance;
  }
  span {
    display: inline;
    padding: 0.08em 0.42em 0.12em;
    border-radius: 0.18em;
    box-decoration-break: clone;
    -webkit-box-decoration-break: clone;
    white-space: pre-line;
  }
  .box span {
    background: var(--over);
  }
  .solid span {
    background: var(--video);
  }
  .none span {
    text-shadow:
      0 0 0.12em var(--video),
      0 0.05em 0.18em var(--video),
      0 0 0.5em var(--video);
  }
</style>
