<script lang="ts">
  import { session } from '../api';
  import { clock } from '../clock.svelte';
  import { ago } from '../format/time';
  import { many } from '../format/words';
  import { Lamp } from '../ui';

  /** How loading the provider's channels and movies goes, in one line that is true at every moment. */
  const c = $derived(session.boot?.catalog);
  const loading = $derived(c?.state === 'loading' || (c?.state === 'empty' && session.state === 'ready'));
  const counts = $derived(
    c
      ? [
          c.channels ? many(c.channels, 'channel') : '',
          c.films ? many(c.films, 'movie') : '',
          c.shows ? many(c.shows, 'show') : '',
        ].filter(Boolean)
      : [],
  );
</script>

{#if c}
  <div class="line" role="status">
    {#if loading}
      <p class="t-label">Loading channels and movies{c.stage ? `: ${c.stage.toLowerCase()}` : ''}</p>
      <!-- Four parts, because that is how they come: channels, guide, movies, shows. -->
      <span class="parts" aria-hidden="true">
        {#each [c.channels, c.guide, c.films, c.shows] as n, i (i)}<span class={{ on: n > 0 }}></span>{/each}
      </span>
    {:else if c.problem}
      <p class="t-label problem"><Lamp state="unknown" />{c.problem}</p>
    {:else if c.state === 'stale'}
      <p class="t-label">
        Last refreshed {ago(c.updated, clock.minute).toLowerCase()}. Newer channels and movies may be missing.
      </p>
    {:else if c.state === 'ready'}
      <p class="t-label">Up to date{c.updated ? `, refreshed ${ago(c.updated, clock.minute).toLowerCase()}` : ''}</p>
    {/if}
    {#if counts.length}<p class="t-small ink-2 num">{counts.join(', ')}{loading ? ' so far' : ''}</p>{/if}
  </div>
{/if}

<style>
  .line {
    display: grid;
    gap: var(--s8);
  }
  .problem {
    display: flex;
    align-items: baseline;
    gap: var(--s8);
  }
  .parts {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 2px;
    max-width: 18rem;
  }
  .parts span {
    height: 0.3125rem;
    background: var(--glass-2);
  }
  .parts .on {
    background: var(--ink-1);
  }
</style>
