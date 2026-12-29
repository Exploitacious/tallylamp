<script lang="ts">
  import SubtitleSheet from '../../subtitles/SubtitleSheet.svelte';
  import { untrack } from 'svelte';
  import { play } from '../../lib/actions';
  import { invalidate, marks, notices, type Card, type EpisodeLine, type TitlePage } from '../../lib/api';
  import { setSeen, setSeenAll } from '../../lib/api/acts';
  import { many } from '../../lib/format/words';
  import { Button, Icon, Skeleton, Tabs, type MenuItems } from '../../lib/ui';
  import { router } from '../../router';
  import EpisodeRow from './EpisodeRow.svelte';
  import { folded, inOrder, parts, seasonName, upTo } from './episodes';
  import { later } from '../../lib/api/later';

  /** The seasons of a show. It opens on the one the person is in, with what they already watched folded into one line. */
  interface Props {
    page: TitlePage;
    next: string | undefined;
  }
  let { page, next }: Props = $props();
  const seasons = $derived(inOrder(page.seasons ?? []));
  const asked = $derived(router.match?.query.get('season') ?? undefined);

  // Where the person was when the page opened: marking an episode later must not send them to another season.
  let start = $state<number>();
  $effect.pre(() => {
    if (start === undefined && seasons.length)
      start = untrack(() => (next ? parts(next)?.season : undefined)) ?? seasons[0]!.number;
  });
  const now = $derived(
    seasons.find((s) => String(s.number) === asked) ?? seasons.find((s) => s.number === start) ?? seasons[0],
  );

  /** Folds are decided once for a season, so nothing closes under the pointer when an episode is marked. */
  let folds = $state<Record<number, number>>({});
  folds = router.remember('folds', (): Record<number, number> => ({ ...folds })) ?? {};
  $effect.pre(() => {
    const s = now;
    if (!s || untrack(() => folds[s.number]) !== undefined) return;
    folds[s.number] = untrack(() => folded(s.episodes, next, (e) => marks.seen(e)));
  });
  const fold = $derived(now ? (folds[now.number] ?? 0) : 0);

  const count = $derived(now?.episodes.filter((e) => marks.seen(e)).length ?? 0);
  const all = $derived(!!now && count === now.episodes.length);

  const cardOf = (e: EpisodeLine): Card => {
    return {
      key: e.key,
      kind: 'episode',
      title: page.card.title,
      play: { key: e.key },
      ...(e.name ? { sub: e.name } : {}),
      ...(e.stillId ? { wide: e.stillId } : {}),
      ...(page.card.poster ? { poster: page.card.poster } : {}),
      ...(page.card.hue ? { hue: page.card.hue } : {}),
      ...(e.progress ? { progress: e.progress } : {}),
    };
  };
  let subbed = $state.raw<{ key: string; name: string }>();
  let subs = $state(false);

  function items(e: EpisodeLine): MenuItems {
    const seen = marks.seen(e);
    const resumes = !seen && e.progress;
    const before = upTo(seasons, e.key, (x) => marks.seen(x));
    const card = cardOf(e);
    const [show, title] = [page.title.key, page.card.title];
    return [
      { label: resumes ? 'Resume' : 'Play', icon: 'play', run: () => play(card.play!, card) },
      resumes && { label: 'Start over', icon: 'restart', run: () => play({ ...card.play!, at: 0 }, card) },
      null,
      {
        label: seen ? 'Mark as unwatched' : 'Mark as watched',
        icon: 'check',
        run: () => setSeen(e.key, !seen, e.name || `Episode ${e.number}`),
      },
      before.length > (seen ? 0 : 1) && {
        label: 'Mark this and earlier as watched',
        icon: 'check',
        note: many(before.length, 'episode'),
        run: () => void setSeenAll(before, true, `${many(before.length, 'episode')} marked as watched.`),
      },
      {
        label: 'Subtitles',
        icon: 'captions',
        run: () => (
          (subbed = { key: e.key, name: `${title}, ${e.name || `episode ${e.number}`}` }),
          (subs = true)
        ),
      },
      !e.inHouse && {
        label: 'Save to server',
        icon: 'fetch',
        run: () =>
          void later.fetchTitle(e.key).then(
            () => {
              invalidate(`title/${show}`);
              notices.say(`Saving ${e.name || `Episode ${e.number}`} to server.`, { kind: 'good' });
            },
            (err: unknown) => notices.fail(err),
          ),
      },
    ];
  }
  function markSeason() {
    if (!now) return;
    const change = now.episodes.filter((e) => marks.seen(e) === all).map((e) => e.key);
    void setSeenAll(change, !all, `Marked ${seasonName(now)} as ${all ? 'unwatched' : 'watched'}.`);
  }
</script>

<section aria-label="Episodes">
  {#if now}
    {#if seasons.length > 1}
      <Tabs
        label="Seasons"
        tabs={seasons.map((s) => ({ value: String(s.number), label: seasonName(s) }))}
        value={String(now.number)}
        onchange={(season) => router.query({ season })}
      />
    {/if}
    <div class="head">
      <p class="t-label ink-2 num">
        {many(now.episodes.length, 'episode')}{count ? `, ${all ? 'all' : count} watched` : ''}{now.line
          ? `. ${now.line}${now.episodes.some((e) => e.line) ? ', unless it says otherwise' : ''}`
          : ''}
      </p>
      {#if now.episodes.length}
        <Button kind="quiet" size="s" icon="check" onclick={markSeason}>
          {all ? 'Mark all as unwatched' : 'Mark all as watched'}
        </Button>
      {/if}
    </div>
    {#key now.number}
      <ul data-nav="list" data-enter="current">
        {#if fold}
          <li>
            <button type="button" class="fold t-label" onclick={() => (folds[now.number] = 0)}>
              <Icon name="check" size={1.125} />
              <span class="num">Episodes 1 to {now.episodes[fold - 1]!.number}, watched</span>
              <span class="show ink-2">Show watched episodes</span>
            </button>
          </li>
        {/if}
        {#each now.episodes.slice(fold) as e (e.key)}
          <EpisodeRow episode={e} card={cardOf(e)} next={e.key === next} items={() => items(e)} />
        {/each}
      </ul>
    {/key}
  {:else if page.pending}
    <div class="wait" aria-hidden="true">
      <Skeleton w="16rem" h="1.25rem" />
      {#each [0, 1, 2] as i (i)}
        <div>
          <Skeleton kind="tube" w="min(11.25rem, 40vw)" ratio="16 / 9" />
          <span class="t-label"><Skeleton w="{16 - i * 3}rem" /><Skeleton w="min(34rem, 100%)" /></span>
        </div>
      {/each}
    </div>
    <span class="vh" role="status">Loading episodes</span>
  {:else}
    <p class="t-body ink-2 none">Your provider lists no episodes for this show.</p>
  {/if}
</section>
{#if subbed}
  <SubtitleSheet bind:open={subs} key={subbed.key} title={subbed.name} />
{/if}

<style>
  /* The action stands beside the count where both have room, and on a line of its own where not. */
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s4) var(--s16);
    min-height: var(--control);
    margin: var(--s12) 0 var(--s8);
  }
  .head > p {
    flex: 1 1 14rem;
  }
  .head > :global(.button) {
    flex: none;
    margin-inline: calc(-1 * var(--s12));
  }
  ul {
    display: grid;
    gap: var(--s4);
  }
  .fold {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s12);
    width: calc(100% + 2 * var(--s12));
    min-height: calc(var(--control) + 0.25rem);
    margin-inline: calc(-1 * var(--s12));
    padding: 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-1);
    color: var(--ink-2);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .show {
    margin-left: auto;
    text-decoration: underline;
    text-decoration-color: var(--line-2);
    text-underline-offset: 0.25em;
  }
  .wait {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
    padding-top: var(--s12);
  }
  .wait div {
    display: flex;
    gap: var(--s24);
  }
  .wait div > :global(.tube) {
    flex: none;
  }
  .wait div span {
    flex: 1;
    min-width: 0;
  }
  .none {
    padding-block: var(--s16);
  }
  @media (hover: hover) {
    .fold:hover {
      background: var(--glass-2);
      color: var(--ink-1);
    }
  }
</style>
