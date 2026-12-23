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
  <button type="button" class="open" aria-label="Back to the full picture" onclick={open}></button>
  <IconButton icon="expand" label="Full picture" hint="v" kind="over" size="s" onclick={open} />
  <span class="gap"></span>
  <IconButton
    icon={going ? 'pause' : 'play'}
    label={going ? 'Pause' : 'Play'}
    kind="over"
    size="s"
    onclick={() => player.toggle()}
  />
  <IconButton
    icon={quiet ? 'mute' : 'volume'}
    label={quiet ? 'Turn the sound on' : 'Mute'}
    kind="over"
    size="s"
    onclick={() => player.toggleMute()}
  />
  <IconButton icon="close" label="Stop" kind="over" size="s" onclick={() => void player.stop()} />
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
  .gap {
    flex: 1;
    pointer-events: none;
  }
  .line {
    position: absolute;
    inset: auto 0 0;
  }
</style>
