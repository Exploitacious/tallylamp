<script lang="ts">
  import { playCard, titleHref } from '../../lib/actions';
  import { cardMenu } from '../../lib/menus';
  import { marks, type Card } from '../../lib/api';
  import { left } from '../../lib/format/time';
  import { episodeCode } from '../../lib/format/words';
  import { Button, contextMenu, EmptyState, IconButton, menu, Poster, Progress } from '../../lib/ui';
  import { router } from '../../router';
  import Head from './Head.svelte';

  let { cards }: { cards: Card[] } = $props();
  const shown = $derived(cards.filter((c) => !marks.removed(c.play?.key ?? c.key)));
  const part = (c: Card) => (c.progress?.dur ? c.progress.pos / c.progress.dur : 0);
  const verb = (c: Card) => {
    const code = episodeCode(c.play?.key ?? '');
    return [part(c) > 0 ? 'Resume' : 'Play', code].filter(Boolean).join(' ');
  };
</script>

<Head title="Shows in progress" />
{#if shown.length}
  <ul data-nav="grid">
    {#each shown as c (c.key)}
      <li
        {@attach contextMenu(
          () => cardMenu(c),
          () => c.title,
        )}
      >
        <a class="poster" href={titleHref(c.key)} tabindex="-1" aria-hidden="true">
          <Poster card={{ ...c, progress: undefined }} width={104} />
        </a>
        <div class="words">
          <h2 class="t-head cut"><a href={titleHref(c.key)}>{c.title}</a></h2>
          <p class="t-label ink-2 cut num">{c.sub ?? 'Next episode'}</p>
          {#if part(c) > 0}
            <div class="rail t-small ink-2 num">
              <Progress value={part(c)} label="Progress" /><span>{left(c.progress!.dur - c.progress!.pos)}</span>
            </div>
          {/if}
          <div class="do" data-nav="row">
            <Button kind="primary" size="s" icon="play" data-fk={c.key} onclick={() => playCard(c)}>{verb(c)}</Button>
            <IconButton
              icon="more"
              label="More for {c.title}"
              size="s"
              onclick={(e) => menu.open(cardMenu(c), { at: e.currentTarget, title: c.title })}
            />
          </div>
        </div>
      </li>
    {/each}
  </ul>
{:else}
  <EmptyState title="No shows in progress" say="Start an episode to see the next one here." icon="shows">
    <Button kind="primary" href={router.href('shows')}>Browse shows</Button>
  </EmptyState>
{/if}

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 25rem), 1fr));
    gap: var(--s24);
  }
  /* Where large text leaves no room beside the poster, the words go under it. */
  li {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s16);
    min-width: 0;
  }
  .poster {
    flex: none;
    width: 6.5rem;
  }
  .words {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: center;
    gap: 0.375rem;
    flex: 1 1 9rem;
    min-width: 0;
  }
  h2 a:hover {
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 0.25em;
  }
  .rail {
    display: flex;
    align-items: center;
    gap: var(--s8);
    max-width: 18rem;
  }
  .rail > :global(.progress) {
    flex: 1;
  }
  .do {
    display: flex;
    gap: var(--s4);
    margin-top: var(--s8);
  }
  @media (max-width: 18rem) {
    .words > .cut {
      white-space: normal;
    }
    .do {
      flex-wrap: wrap;
    }
  }
</style>
