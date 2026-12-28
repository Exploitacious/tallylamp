<script lang="ts">
  import { marks, type Team } from '../../lib/api';
  import { setFollow } from '../../lib/api/acts';
  import { teamCode } from '../../lib/format/words';
  import { Button, EmptyState, EventTile, IconButton, Plate } from '../../lib/ui';
  import { router } from '../../router';
  import Head from './Head.svelte';

  let { teams }: { teams: Team[] } = $props();
  /** Soonest first; the ones without a game keep their place at the end. */
  const shown = $derived(
    teams
      .filter((t) => marks.followed(t.key, true))
      .sort(
        (a, b) => (a.next?.on?.start ?? a.next?.starts ?? Infinity) - (b.next?.on?.start ?? b.next?.starts ?? Infinity),
      ),
  );
</script>

<Head title="Teams" />
{#if shown.length}
  <ul data-nav="grid">
    {#each shown as t (t.key)}
      <li data-hue={t.next?.hue ?? 'sport'}>
        <div class="who">
          <Plate name={teamCode(t.name)} hue={t.next?.hue ?? 'sport'} width={3.25} />
          <h2 class="t-head cut-2">{t.name}</h2>
          <IconButton
            icon="starOn"
            label="Stop following {t.name}"
            pressed
            size="s"
            onclick={() => setFollow(t.key, false, t.name)}
          />
        </div>
        {#if t.next}<EventTile event={t.next} />
        {:else}<p class="none t-label ink-2">No game listed yet. It appears here when your provider lists one.</p>{/if}
      </li>
    {/each}
  </ul>
{:else}
  <EmptyState title="No teams followed" say="Open a game's menu in Events and choose Follow this team." icon="events">
    <Button kind="primary" href={router.href('events')}>Browse events</Button>
  </EmptyState>
{/if}

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 19rem), 1fr));
    gap: var(--s32) var(--s24);
  }
  /* A column that may be narrower than its longest line, or a long name makes the page wider than the phone. */
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s12);
    min-width: 0;
  }
  .who {
    display: flex;
    align-items: center;
    gap: var(--s12);
  }
  h2 {
    flex: 1;
    min-width: 0;
  }
  /* Large text on a phone: the name has a line of its own, under the initials and the star. */
  @media (max-width: 18rem) {
    .who {
      flex-wrap: wrap;
      justify-content: space-between;
    }
    h2 {
      order: 1;
      flex-basis: 100%;
    }
  }
  .none {
    display: grid;
    align-items: center;
    height: 8.25rem;
    padding: var(--s16);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--glass-1);
  }
</style>
