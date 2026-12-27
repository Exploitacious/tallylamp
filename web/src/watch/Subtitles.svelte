<script lang="ts">
  import { tick } from 'svelte';
  import { session } from '../lib/api';
  import { player } from '../lib/player';
  import { cuesAt, sameLines, type Line } from '../lib/player/cues';
  import { clearOf, controlsOver } from './clear';

  interface Props {
    video: HTMLVideoElement | undefined;
  }
  let { video }: Props = $props();

  let lines = $state.raw<Line[]>([]);
  const track = $derived(player.pip ? undefined : player.textTrack);
  let box = $state<HTMLDivElement>();
  let area = $state<HTMLDivElement>();

  /** Smaller than this cannot be read at all. */
  const LEAST = 13;
  let fitted = '';
  /**
   * The room between whatever lies over the picture, and in it the person's size, or as near to it as fits. Asked with every
   * look at the track: controls come and go by themselves, and move.
   */
  function place(): void {
    if (!box || !area) return;
    const room = clearOf(box.clientWidth, box.clientHeight, controlsOver(box));
    const at = `${room.top}px ${room.right}px ${room.bottom}px ${room.left}px`;
    const said = `${at} ${box.clientWidth} ${box.clientHeight} ${area.textContent} ${session.prefs.subtitleSize}`;
    if (said === fitted) return;
    fitted = said;
    area.style.inset = at;
    let fit = 1;
    box.style.setProperty('--fit', '1');
    const style = getComputedStyle(area);
    const has = area.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom);
    const needs = () => [...area!.children].reduce((n, c) => n + (c as HTMLElement).offsetHeight, 0);
    const text = area.querySelector('p');
    while (needs() > has && text && parseFloat(getComputedStyle(text).fontSize) > LEAST) {
      fit *= 0.9;
      box.style.setProperty('--fit', String(fit));
    }
  }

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
      if (!sameLines(now, lines)) {
        lines = now;
        void tick().then(place);
      } else if (lines.length) place();
    };
    fitted = '';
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
    bind:this={box}
    class={['subs', session.prefs.subtitleBack || 'box']}
    style:--size={(session.prefs.subtitleSize || 100) / 100}
    aria-hidden="true"
  >
    <div bind:this={area} class="area">
      <div>{@render group(top)}</div>
      <div>{@render group(bottom)}</div>
    </div>
  </div>
{/if}

<style>
  /* The size follows the picture, so it reads the same in the corner, on a phone and across the room. */
  .subs {
    position: absolute;
    inset: 0;
    container-type: size;
    pointer-events: none;
    color: var(--over-ink);
    text-align: center;
  }
  .area {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    padding: 4cqh 6cqw 5cqh;
  }
  p {
    margin-top: 0.15em;
    font-size: 1.25rem; /* tokens-ok: for browsers without container units */
    /* The person's own size, of this picture, and never under the smallest text: smaller cannot be read at all. */
    font-size: max(0.8125rem, clamp(0.8125rem, 5.4cqh, 4.6cqw) * var(--size) * var(--fit, 1)); /* tokens-ok */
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
