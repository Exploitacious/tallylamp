<script lang="ts">
  import { player } from '../lib/player';
  import { IconButton, Progress } from '../lib/ui';
  import { router } from '../router';

  /**
   * What can be done with a small picture, over the picture: a press anywhere brings it back to full size. For the mini player and for
   * a page that keeps the picture beside what it shows. It stands in the slot; the picture lets every press through to it.
   */
  const going = $derived(player.status === 'playing' || player.status === 'waiting' || player.status === 'tuning');
  const quiet = $derived(player.muted || player.tapForSound);
  const open = () => player.target && router.go(router.href('watch', { key: player.target.key }));
</script>

<div class={['over', { stay: player.tapForSound || player.status === 'paused' }]} data-theme="dark">
  <button type="button" class="open" aria-label="Return to player" onclick={open}></button>
  <IconButton icon="expand" label="Expand player" hint="v" kind="over" size="s" onclick={open} data-over-picture />
  <span class="gap"></span>
  <IconButton
    icon={going ? 'pause' : 'play'}
    label={going ? 'Pause' : 'Play'}
    kind="over"
    size="s"
    onclick={() => player.toggle()}
    data-over-picture
  />
  <IconButton
    icon={quiet ? 'mute' : 'volume'}
    label={quiet ? 'Unmute' : 'Mute'}
    kind="over"
    size="s"
    onclick={() => player.toggleMute()}
    data-over-picture
  />
  <IconButton icon="close" label="Stop" kind="over" size="s" onclick={() => void player.stop()} data-over-picture />
  {#if player.duration && !player.isLive}
    <span class="line"><Progress value={player.position / player.duration} over /></span>
  {/if}
</div>

<style>
  .over {
    position: absolute;
    inset: 0;
    z-index: 42; /* over the picture, which lies over the page */
    display: flex;
    align-items: flex-start;
    gap: 0.25rem;
    padding: 0.5rem;
    opacity: 0;
    transition: opacity var(--quick) linear;
  }
  .over:hover,
  .over:focus-within,
  .stay {
    opacity: 1;
  }
  .open {
    position: absolute;
    inset: 0;
    cursor: inherit;
  }
  .over > :global(.ib) {
    position: relative;
  }
  /* Large text does not grow the picture under them: they stop growing too, and stay a finger wide. */
  .over > :global(.ib.s) {
    width: min(calc(var(--control) - 0.5rem), 44px);
    height: min(calc(var(--control) - 0.5rem), 44px);
  }
  .gap {
    flex: 1;
    pointer-events: none;
  }
  .line {
    position: absolute;
    inset: auto 0 0;
  }
</style>
