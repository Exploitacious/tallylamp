<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { pageHref } from '../../lib/actions';
  import { notices, session, type Card } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { clock } from '../../lib/clock.svelte';
  import { firstDo } from '../../lib/does';
  import { focus, focusFirst, navHost, type Dir } from '../../lib/focus';
  import { count, many } from '../../lib/format/words';
  import { commands } from '../../lib/search/commands';
  import { finder } from '../../lib/search/finder.svelte';
  import { recent } from '../../lib/search/recent.svelte';
  import { Button, Chips, EmptyState, menu, RowCard, Skeleton } from '../../lib/ui';
  import { rem } from '../../lib/ui';
  import { router } from '../../router';
  import { arrange, firstOf, nameOf, type Section } from './arrange';
  import { overLine } from './over';
  import Commands from './Commands.svelte';
  import RowTools from './RowTools.svelte';
  import { answerMenu } from './saved.svelte';
  import Start from './Start.svelte';
  import TopAnswer from './TopAnswer.svelte';

  let width = $state(0);
  const columns = $derived(Math.max(1, Math.min(3, Math.floor(width / (rem() * 21)))));
  /** A show that is away for a while can be recorded from the day it is back. */
  const wishable = $derived(
    !session.kid &&
      !!session.features?.recording &&
      (finder.answers?.q.length ?? 0) > 3 &&
      /\p{L}/u.test(finder.answers?.q ?? '') &&
      (!finder.found?.top || finder.found.top.kind === 'show') &&
      !finder.found?.groups.some((g) => /^(?:on-now|past|upcoming)$/.test(g.id) && g.cards.length > 0),
  );
  function wish() {
    const title = finder.answers?.q.trim();
    finder.hide();
    void import('../../series/open').then((m) => m.openSeries({ title }));
  }
  const all = $derived(
    finder.found && finder.answers ? arrange(finder.found, finder.numbers, finder.answers.q, columns) : undefined,
  );
  /** One kind of thing out of all that was found. It stays while a person goes on typing, and steps aside when there is none of it. */
  let kind = $state('');
  const KINDS: Record<string, string> = {
    channel: 'channels',
    film: 'films',
    show: 'shows',
    event: 'events',
    person: 'people',
  };
  const kinds = $derived(all?.columns.flat() ?? []);
  const only = $derived(kinds.find((s) => s.id === kind));
  const laid = $derived(
    all && only
      ? { ...all, top: all.top && KINDS[all.top.kind] === only.id ? all.top : undefined, columns: [[only]] }
      : all,
  );
  /** All of one kind: the pages of it that were asked for, in the order of the search. */
  const PAGED = ['channels', 'films', 'shows'];
  let pages = $state.raw<{ kind: string; cards: Card[]; total: number }>();
  let paging = $state(false);
  async function more(id: string): Promise<void> {
    const q = finder.answers?.q;
    const every = finder.answers?.all ?? false;
    if (!q || paging) return;
    paging = true;
    try {
      const had = pages?.kind === id ? pages.cards : [];
      const got = (await later.searchPage(q, every, id, had.length)).groups[0];
      // Somebody typed on meanwhile: this page answers the old words.
      if (finder.answers?.q === q && got) pages = { kind: id, cards: [...had, ...got.cards], total: got.total };
    } catch (err) {
      notices.fail(err);
    } finally {
      paging = false;
    }
  }
  function every(id: string): void {
    kind = id;
    if (pages?.kind !== id) void more(id);
  }
  const paged = $derived(pages && only && pages.kind === only.id ? pages : undefined);

  /** Groups somebody asked to see all of. A new question starts over. */
  let whole = $state<string[]>([]);
  $effect(() => {
    void finder.answers?.q;
    void finder.answers?.all;
    whole = [];
    pages = undefined;
  });
  const shown = (s: Section, i: number) =>
    only || whole.includes(s.id) ? s.cards.length : firstOf(s, columns, i === 0);
  const hidden = $derived(finder.found?.hidden ?? 0);
  /**
   * Whether nothing found is nothing anywhere: not while some is held back, and not for a child, who is not told how much
   * is. Lists that are still loading have not been searched at all.
   */
  const none = $derived(
    `No results for “${finder.answers?.q}”${!finder.all && (hidden > 0 || session.kid) ? ' in your languages' : ''}`,
  );
  const searchHref = () => router.href('search', {}, { q: finder.words, all: finder.all });

  /** These words led somewhere: worth offering again. Here, since nothing before the first search needs it. */
  function used() {
    if (finder.words && !finder.command) recent.add(finder.words);
  }
  /** Opens a page about an answer, with the answers left behind it for Back. */
  function open(c: Card) {
    used();
    const href = pageHref(c);
    if (finder.open) router.go(href, { behind: { href: searchHref(), focus: `=${c.key}` } });
    else router.go(href);
  }
  function done() {
    used();
    finder.hide();
  }
  /** Presses on answers end here: what played is done with, what leads somewhere leaves the answers behind it. */
  function pressed(e: MouseEvent) {
    const a = (e.target as Element).closest<HTMLAnchorElement>('a[href]');
    if (!a || menu.now) return;
    if (e.defaultPrevented) return done();
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    used();
    if (!finder.open) return;
    e.preventDefault();
    const focus = a.dataset.fk;
    router.go(a.href, { behind: { href: searchHref(), focus: focus && `=${focus}` } });
  }
  onMount(() =>
    finder.onenter((page) => {
      // With only one kind showing, the best of that kind is what is meant.
      const top = laid?.top ?? only?.cards[0];
      if (!top) return;
      if (page) return open(top);
      const first = firstDo(top, clock.now());
      if (first.opens) return open(top);
      first.run();
      if (first.plays) done();
    }),
  );

  let panel = $state<HTMLElement>();
  // A late answer rebuilds the lists under somebody who is already moving through them: they stay on what they
  // were on, or on what stands in its place now.
  $effect.pre(() => {
    void laid;
    const at = document.activeElement as HTMLElement | null;
    if (!panel?.contains(at) || !at) return;
    const key = at.dataset.fk;
    const rows = (col: Element | undefined) => [...(col?.querySelectorAll<HTMLElement>('[data-item]') ?? [])];
    const cols = () => [...(panel?.querySelectorAll('.col') ?? [])];
    const col = cols().findIndex((c) => c.contains(at));
    const row = rows(cols()[col]).indexOf(at);
    void tick().then(() => {
      if (at.isConnected && document.activeElement === at) return;
      if (
        document.activeElement &&
        document.activeElement !== document.body &&
        !panel?.contains(document.activeElement)
      )
        if (document.activeElement.tagName !== 'DIALOG') return; // they went elsewhere themselves
      const same = key && panel?.querySelector<HTMLElement>(`[data-fk="${CSS.escape(key)}"]`);
      const there = rows(cols()[col] ?? cols()[0]);
      const el = same || (row >= 0 && there[Math.min(row, there.length - 1)]);
      if (el) el.focus({ preventScroll: true });
      else if (panel) focusFirst(panel);
    });
  });
  /** Down from the best answer is the first of the rest, and up from the head of a column is the best answer: a list, as it reads. */
  const fromTop = {
    move(dir: Dir) {
      const next = dir === 'down' && panel?.querySelector<HTMLElement>('.cols [data-item]');
      if (next) focus(next);
      return !!next;
    },
  };
  const fromRest = {
    move(dir: Dir, from: HTMLElement) {
      const col = from.closest('.col');
      if (dir === 'right') {
        // Nothing further out: stay. A column that has the page to itself is several answers across.
        const edge = from.getBoundingClientRect().right;
        const beside = [...(col?.querySelectorAll('[data-item]') ?? [])].some(
          (el) => el.getBoundingClientRect().left >= edge,
        );
        return !beside && !col?.nextElementSibling;
      }
      if (dir !== 'up' || col?.querySelector('[data-item]') !== from) return false;
      const top = panel?.querySelector<HTMLElement>('.best [data-autofocus]');
      if (top) focus(top);
      return !!top;
    },
  };

  /** What is on screen, for somebody who hears the page. Nothing while the answer to these words is on its way. */
  const say = $derived.by(() => {
    if (!finder.words) return '';
    if (finder.command) return commands(finder.words).length ? '' : 'No matching command.';
    if (finder.error)
      return laid
        ? `${finder.error.message} Showing results for “${finder.answers?.q}”.`
        : `Search failed. ${finder.error.message}`;
    if (!finder.current || !laid) return '';
    const n = (laid.top ? 1 : 0) + laid.columns.flat().reduce((sum, s) => sum + s.total, 0);
    if (!n) return `${none}.`;
    return [
      finder.found?.fixed && `No results for “${finder.answers?.q}”. Showing results for ${finder.found.fixed}.`,
      `${many(n, 'result')}${only ? ` in ${only.title}` : ''}.`,
      laid.top && `${laid.top.title} is first.`,
    ]
      .filter(Boolean)
      .join(' ');
  });
</script>

<!-- The presses are those of the links inside. -->
<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div
  class="panel"
  id="results"
  data-results
  data-nav="free"
  bind:this={panel}
  bind:clientWidth={width}
  onclick={pressed}
>
  <p class="vh" role="status">{say}</p>
  {#if finder.command}
    <Commands />
  {:else if !finder.words}
    <Start ondone={done} />
  {:else if laid}
    {#if finder.error}
      <div class="said t-label">
        <p>{finder.error.message} Showing results for “{finder.answers?.q}”.</p>
        <Button size="s" onclick={() => finder.retry()}>Try again</Button>
      </div>
    {:else if finder.found?.fixed}
      <p class="said t-label">
        <span>
          No results for “{finder.answers?.q}”. Showing results for <b>{finder.found.fixed}</b>.
        </span>
      </p>
    {/if}
    {#if kinds.length > 1}
      <Chips
        label="Result type"
        chips={[
          { value: '', label: 'Everything' },
          ...kinds.map((s) => ({ value: s.id, label: s.title, count: s.total })),
        ]}
        value={only ? kind : ''}
        onchange={(v) => (kind = v)}
      />
    {/if}
    {#if laid.top}<div class="best" {@attach navHost(fromTop)}>
        <TopAnswer card={laid.top} onopen={open} ondone={done} />
      </div>{/if}
    {#if laid.columns.length}
      <div class="cols" style:--n={laid.columns.length === 1 ? 1 : columns} {@attach navHost(fromRest)}>
        {#each laid.columns as col, c (c)}
          <div class="col">
            {#each col as s, i (s.id)}
              <section aria-labelledby="g-{s.id}">
                <h2 id="g-{s.id}" class="t-head">
                  {s.title}<span class="t-small ink-2 num">{count(s.total)}</span>
                </h2>
                <div class="rows" data-nav="grid">
                  {#each paged ? paged.cards : s.cards.slice(0, shown(s, i)) as card (nameOf(card))}
                    <RowCard
                      {card}
                      sub={overLine(card, clock.minute, session.prefs.clock24)}
                      menu={() => answerMenu(card)}
                    >
                      {#snippet trailing()}<RowTools {card} />{/snippet}
                    </RowCard>
                  {/each}
                </div>
                {#if paged}
                  {#if paged.cards.length < paged.total}
                    <Button kind="quiet" size="s" busy={paging} onclick={() => void more(s.id)}>
                      {count(paged.total - paged.cards.length)} more
                    </Button>
                  {/if}
                {:else if PAGED.includes(s.id) && s.total > s.cards.length}
                  <Button kind="quiet" size="s" busy={paging} onclick={() => every(s.id)}>
                    All {many(s.total, s.id === 'films' ? 'movie' : s.id.slice(0, -1))}
                  </Button>
                {:else if s.cards.length > shown(s, i)}
                  <Button kind="quiet" size="s" onclick={() => (whole = [...whole, s.id])}>
                    {s.cards.length - shown(s, i)} more
                  </Button>
                {/if}
              </section>
            {/each}
          </div>
        {/each}
      </div>
    {:else if !laid.top}
      <div class="none">
        <EmptyState
          title={none}
          say={session.boot?.catalog.state === 'loading'
            ? 'Channels and movies are still loading. They can be found as they arrive.'
            : "Try fewer letters, or an actor's name."}
          icon="search"
        >
          {#if hidden}<Button kind="primary" onclick={() => finder.everything(true)}>
              Show {many(hidden, 'match', 'matches')} from other languages and countries
            </Button>
          {:else if !finder.all}<Button onclick={() => finder.everything(true)}>Show all languages</Button>{/if}
          {#if wishable}<Button icon="record" onclick={wish}>Record it when it airs</Button>{/if}
        </EmptyState>
      </div>
    {/if}
    {#if (laid.top || laid.columns.length) && wishable}
      <div class="more">
        <span class="t-small ink-2">No upcoming programs match your search.</span>
        <Button kind="quiet" size="s" icon="record" onclick={wish}>Record it when it airs</Button>
      </div>
    {/if}
    {#if (laid.top || laid.columns.length) && (hidden > 0 || finder.all)}
      <div class="more">
        {#if finder.all}
          <span class="t-small ink-2">Showing every language and country, including empty event channels.</span>
          <Button kind="quiet" size="s" onclick={() => finder.everything(false)}>Show my usual results</Button>
        {:else}
          <span class="t-small ink-2">
            {many(hidden, 'more match', 'more matches')} in other languages and countries.
          </span>
          <Button kind="quiet" size="s" onclick={() => finder.everything(true)}>Show all</Button>
        {/if}
      </div>
    {/if}
  {:else if finder.error}
    <div class="none">
      <EmptyState title="Search failed" say={finder.error.message} icon="refresh">
        <Button kind="primary" onclick={() => finder.retry()}>Try again</Button>
      </EmptyState>
    </div>
  {:else}
    <Skeleton kind="tube" h="11rem" />
    <div class="cols" style:--n={columns}>
      {#each { length: columns } as _, c (c)}
        <div class="wait">
          {#each [0, 1, 2, 3, 4] as i (i)}<Skeleton kind="cell" h="3rem" />{/each}
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .panel {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  /* Its chips reach as far as the answers do, not to the edge of the window: the panel is not as wide as a page. */
  .panel :global(.chips) {
    margin-inline: 0;
    padding-inline: var(--s8);
    scroll-padding-inline: var(--s8);
  }
  .said {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s16);
    padding: 0 var(--s8);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: var(--s24);
    align-items: start;
  }
  .col {
    display: grid;
    gap: var(--s24);
    min-width: 0;
  }
  h2 {
    display: flex;
    align-items: baseline;
    gap: var(--s8);
    padding: 0 var(--s8) var(--s4);
  }
  .rows {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 21rem), 1fr));
    column-gap: var(--s16);
  }
  .none {
    padding: 0 var(--s8);
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
    padding: var(--s8) var(--s8) 0;
    box-shadow: 0 -1px var(--line-1);
  }
  .wait {
    display: grid;
    gap: var(--s12);
  }
</style>
