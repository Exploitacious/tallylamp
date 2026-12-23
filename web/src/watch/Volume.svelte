<script lang="ts">
  import { player } from '../lib/player';
  import { IconButton } from '../lib/ui';

  // The button mutes; the bar beside it opens under the pointer or the keyboard and is drawn like the one above it.
  const quiet = $derived(player.muted || player.tapForSound || player.volume === 0);
  const level = $derived(quiet ? 0 : player.volume);
  let bar = $state<HTMLElement>();
  let held = $state(false);
  const set = (e: PointerEvent) => {
    const r = bar!.getBoundingClientRect();
    player.setVolume((e.clientX - r.left) / r.width);
  };
</script>

<div class={['volume', { held }]}>
  <IconButton
    icon={quiet ? 'mute' : player.volume < 0.5 ? 'volumeLow' : 'volume'}
    label={quiet ? 'Sound on' : 'Mute'}
    hint="m"
    kind="bare"
    onclick={() => player.toggleMute()}
  />
  {#if player.volumeSettable}
    <div
      bind:this={bar}
      class="bar"
      role="slider"
      tabindex="0"
      aria-label="Volume"
      aria-valuemin="0"
      aria-valuemax="100"
      aria-valuenow={Math.round(level * 100)}
      onpointerdown={(e) => {
        bar?.setPointerCapture(e.pointerId);
        held = true;
        set(e);
      }}
      onpointermove={(e) => held && set(e)}
      onpointerup={() => (held = false)}
      onpointercancel={() => (held = false)}
      onkeydown={(e) => {
        const by = { ArrowLeft: -0.05, ArrowRight: 0.05 }[e.key];
        if (!by) return;
        e.preventDefault();
        player.setVolume(level + by);
      }}
    >
      <i><b style:transform="scaleX({level})"></b></i>
    </div>
  {/if}
</div>

<style>
  .volume {
    display: flex;
    align-items: center;
  }
  .bar {
    display: flex;
    align-items: center;
    width: 0;
    height: 2.25rem;
    margin-right: 0;
    opacity: 0;
    cursor: pointer;
    touch-action: none;
    border-radius: var(--cell);
  }
  .volume:hover .bar,
  .volume:focus-within .bar,
  .held .bar {
    width: 5.5rem;
    margin-right: var(--s8);
    opacity: 1;
    transition: opacity var(--calm) linear;
  }
  i {
    display: block;
    width: 100%;
    height: 0.25rem;
    border-radius: 1px;
    background: var(--over-far);
    overflow: hidden;
  }
  b {
    display: block;
    height: 100%;
    background: var(--over-ink);
    transform-origin: left;
  }
  .bar:hover i,
  .bar:focus-visible i {
    transform: scaleY(1.5);
  }
</style>
