<script lang="ts">
  import { Icon } from '../lib/ui';
  import { stage } from './stage.svelte';

  // The answer to a key or a finger when no button was pressed: seen, and gone.
  const f = $derived(stage.flash);
</script>

{#if f}
  {#key f.kind === 'volume' || f.kind === 'skip' ? f.kind : f.id}
    <div class={['flash', f.kind, { left: (f.by ?? 0) < 0 }]} aria-hidden="true">
      {#if f.kind === 'play' || f.kind === 'pause'}<span class="disc"><Icon name={f.kind} size={2.25} /></span>
      {:else if f.kind === 'skip'}
        <span class="disc">
          <Icon name={(f.by ?? 0) < 0 ? 'back10' : 'ahead30'} size={1.75} />
          <span class="t-head num">{Math.abs(f.by ?? 0)} seconds</span>
        </span>
      {:else if f.kind === 'volume'}
        <span class="level">
          <Icon name={f.level ? (f.level < 0.5 ? 'volumeLow' : 'volume') : 'mute'} size={1.5} />
          <i><b style:transform="scaleX({f.level ?? 0})"></b></i>
          <span class="t-label num">{Math.round((f.level ?? 0) * 100)}</span>
        </span>
      {:else}<span class="level t-label">{f.say}</span>{/if}
    </div>
  {/key}
{/if}

<style>
  .flash {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    color: var(--over-ink);
    pointer-events: none;
    animation: go 750ms linear forwards;
  }
  .volume,
  .say {
    place-items: start center;
    padding-top: calc(4.5rem + env(safe-area-inset-top, 0px));
    animation: none;
  }
  .skip {
    place-items: center end;
    padding: 0 12%;
    animation: none;
  }
  .skip.left {
    place-items: center start;
  }
  .disc {
    display: grid;
    place-items: center;
    place-content: center;
    gap: 0.125rem;
    width: 5.5rem;
    height: 5.5rem;
    border-radius: 1.75rem;
    corner-shape: squircle;
    background: var(--over);
  }
  .level {
    display: flex;
    align-items: center;
    gap: var(--s12);
    padding: var(--s8) var(--s16);
    border-radius: var(--round);
    background: var(--over);
  }
  .level i {
    width: 9rem;
    height: 0.25rem;
    border-radius: 1px;
    background: var(--over-far);
    overflow: hidden;
  }
  .level b {
    display: block;
    height: 100%;
    background: var(--over-ink);
    transform-origin: left;
  }
  .level .num {
    min-width: 1.75rem;
    text-align: right;
  }
  @keyframes go {
    40% {
      opacity: 1;
    }
    to {
      opacity: 0;
    }
  }
</style>
