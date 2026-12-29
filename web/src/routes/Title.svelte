<script lang="ts">
  import { untrack } from 'svelte';
  import { play } from '../lib/actions';
  import { data, invalidate, marks, notices, session, type Card } from '../lib/api';
  import { setSeen } from '../lib/api/acts';
  import { clock } from '../lib/clock.svelte';
  import { beforeWords } from '../lib/format/before';
  import { around, left } from '../lib/format/time';
  import { look } from '../lib/look.svelte';
  import { setTaste } from '../lib/taste/say';
  import { Button, CardShelf, Chips, EmptyState, RowCard, Skeleton, tip } from '../lib/ui';
  import { router } from '../router';
  import CopySheet from './titles/CopySheet.svelte';
  import SubtitleSheet from '../subtitles/SubtitleSheet.svelte';
  import { onNow, parts, primary, trailerUrl } from './titles/episodes';
  import Episodes from './titles/Episodes.svelte';
  import HouseLine from './titles/HouseLine.svelte';
  import Stage from './titles/Stage.svelte';
  import { later } from '../lib/api/later';

  /** A link to an episode opens its show. */
  const asked = () => (router.match?.params.key ?? '').split('/')[0]!;
  let key = $state(untrack(asked));
  $effect.pre(() => {
    if (router.match?.name === 'title') key = asked(); // not while the next page is on its way in
  });
  const page = $derived(data.title(key));
  const t = $derived(page.data);
  $effect(() => {
    if (t && router.match?.name === 'title') router.title = t.card.title;
  });
  // The house says when the rest is here. On a slow browser that can be before anybody listens, so it is asked as well.
  $effect(() => {
    if (!t?.pending) return;
    const again = setInterval(() => void page.refresh(), 4000);
    return () => clearInterval(again);
  });

  const show = $derived(t?.card.kind === 'show');
  const seen = $derived(!!t && marks.seen(t.card));
  /** What is on in the corner. The player is there or on its way; nothing here waits for it. */
  let player = $state.raw<typeof import('../lib/player').player>();
  $effect(() => void import('../lib/player').then((m) => (player = m.player)).catch(() => undefined));
  const main = $derived(t && primary({ ...t, card: { ...t.card, seen } }, (e) => marks.seen(e)));
  const episodes = $derived(new Map(t?.seasons?.flatMap((s) => s.episodes).map((e) => [e.key, e])));
  /** The next one to watch; nothing is next once all of it has been watched. */
  const next = $derived(main?.episode && main.target.at === undefined ? main.episode : undefined);

  /** The copy that will play: the server puts it first. */
  const copy = $derived(t?.copies[0]);
  let copies = $state(false);
  // A TV shows this page's address with "?subtitles=1" for a phone to add a file at.
  let subtitles = $state(untrack(() => router.match?.query.get('subtitles') === '1'));

  function start(over = false) {
    if (!t || !main) return;
    const card = show ? (t.resume?.key === main.episode ? t.resume : undefined) : t.card;
    play({ ...main.target, ...(over ? { at: 0 } : {}) }, card ?? t.card);
  }

  const brings = $derived(show ? main?.episode : t?.card.key);
  const here = $derived(
    show ? !!episodes.get(main?.episode ?? '')?.inHouse : !!t?.card.inHouse || !!t?.fetch?.complete || !!copy?.inHouse,
  );
  const code = $derived.by(() => {
    const p = main?.episode ? parts(main.episode) : undefined;
    return p ? `S${p.season} E${p.number}` : '';
  });
  const trailer = $derived(trailerUrl(t?.trailer));
  const people = $derived([
    // A list that names somebody twice must not break the page.
    ...[...new Set(t?.title.cast)].slice(0, look.frame === 'phone' ? 10 : 16).map((n) => ({
      value: `cast:${n}`,
      label: n,
      href: router.href('search', {}, { q: n }),
    })),
  ]);
  const listed = $derived(!!t && marks.listed(t.card));
  const taste = $derived(t ? marks.taste(t.card) : '');
  const SAY = [
    { is: 'more', label: 'More like this', icon: 'thumb' },
    { is: 'less', label: 'Not for me', icon: 'thumbDown' },
  ] as const;

  /** Their place was moved a long way, here or on another screen: where it was before. */
  const was = $derived(t?.before && beforeWords(t.before, session.screen?.name, clock.minute, session.prefs.clock24));
  function back() {
    if (t?.before && t.resume) play({ key: t.resume.key, at: t.before.pos }, t.resume);
  }

  function watched() {
    if (!t) return;
    setSeen(t.title.key, !seen, t.card.title);
  }
  // Of a version of another length the page's line may be the sentence about it, which stands below already.
  const copyWords = $derived((copy?.odd ? copy.line : t?.line) || copy?.label || '');
  async function other(source: string) {
    if (!t) return;
    try {
      await later.pickCopy(t.title.key, source);
      invalidate(`title/${t.title.key}`);
      start();
    } catch (err) {
      notices.fail(err);
    }
  }
  const phone = $derived(look.frame === 'phone');
  const h24 = $derived(session.prefs.clock24);
  /** "On now, 42 minutes left", "Tomorrow 8:00 PM". */
  const airs = (c: Card) =>
    c.on && c.on.stop > clock.minute
      ? `On now, ${left(c.on.stop - clock.minute)}`
      : around(c.starts ?? 0, clock.minute, h24).replace(/^in /, 'In ');
</script>

{#if t}
  <Stage page={t}>
    <div class="do" data-nav={look.remote ? 'row' : undefined}>
      {#if main}
        <Button kind="primary" size="l" icon="play" class="main" data-autofocus onclick={() => start()}>
          {onNow(main, player?.on ? player.target?.key : undefined) ? 'Playing' : main.label}
        </Button>
      {:else if t.pending}
        <Button kind="primary" size="l" icon="play" class="main" busy data-autofocus>Loading episodes</Button>
      {/if}
      <div class="side">
        {#if main?.resumes}
          <Button size="l" icon="restart" onclick={() => start(true)}>Start over</Button>
        {/if}
        <Button
          size="l"
          icon={listed ? 'check' : 'plus'}
          pressed={listed}
          onclick={() => marks.setListed(t.title.key, !listed, t.card.title)}
        >
          Watchlist
        </Button>
        {#each SAY as s (s.is)}
          <Button
            size="l"
            icon={s.icon}
            class="say"
            pressed={taste === s.is}
            onclick={() => setTaste(t.card, taste === s.is ? '' : s.is)}
            {@attach !look.tv && !phone && tip(() => s.label)}
          >
            {s.label}
          </Button>
        {/each}
        <Button size="l" icon="check" pressed={seen} onclick={watched}>{seen ? 'Watched' : 'Mark as watched'}</Button>
        {#if trailer && !look.tv}
          <Button size="l" icon="outside" href={trailer} outside>Trailer</Button>
        {/if}
      </div>
    </div>
    <div class="how" data-nav={look.remote ? 'row' : undefined}>
      {#if was}
        <Button kind="quiet" icon="back" note={phone ? was.note : undefined} onclick={back}>
          {was.label}{phone ? '' : `, ${was.note}`}
        </Button>
      {/if}
      {#if copy}
        <Button kind="quiet" icon="quality" class="copy" onclick={() => (copies = true)} aria-haspopup="dialog">
          <span class="line">{copyWords}</span>
          <span class="ink-2">{t.copies.length > 1 ? `${t.copies.length} versions` : 'Version details'}</span>
        </Button>
      {/if}
      {#if !show}
        <Button kind="quiet" icon="captions" onclick={() => (subtitles = true)} aria-haspopup="dialog">
          Subtitles
        </Button>
      {/if}
      {#if t.speech}<p class="told spoken t-small ink-2">{t.speech}.</p>{/if}
      {#if copy?.way === 'changed' || copy?.way === 'no' || copy?.odd}<p class="told t-small ink-2">
          {copy.here}.
        </p>{/if}
      {#if t.note}<p class="told t-small ink-2">
          {t.note.say}
          <button type="button" class="link" onclick={() => void other(t.note!.source)}>Play anyway</button>
        </p>{/if}
      {#if brings}
        <HouseLine
          key={brings}
          title={t.title.key}
          name={show ? `Save ${code} to server` : 'Save to server'}
          {here}
          plays={show || !copy || !!copy.inHouse}
          source={show ? undefined : copy?.source}
          status={show ? undefined : (t.fetch ?? null)}
        />
      {/if}
    </div>
  </Stage>

  {#if page.error}<p class="old t-label ink-2" role="status">
      {page.error.message} Showing the last saved details.
      <Button size="s" kind="quiet" busy={page.busy} onclick={() => void page.refresh()}>Try again</Button>
    </p>{/if}

  <div class="below">
    {#if show}
      <Episodes page={t} {next} />
    {/if}

    {#if people.length || t.onTv?.length || t.title.director}
      <div class="about">
        {#if people.length || t.title.director}
          <section>
            <h2 class="t-head">Cast{t.title.director ? ' and director' : ''}</h2>
            <Chips
              label="Search for a person"
              wrap
              value={undefined}
              chips={[
                ...people,
                ...(t.title.director
                  ? [
                      {
                        value: 'director',
                        label: `${t.title.director}, director`,
                        href: router.href('search', {}, { q: t.title.director }),
                      },
                    ]
                  : []),
              ]}
            />
          </section>
        {/if}
        {#if t.onTv?.length}
          <section>
            <h2 class="t-head">On TV</h2>
            <ul data-nav="list">
              {#each t.onTv.slice(0, 4) as c (`${c.key}${c.starts}`)}
                <li><RowCard card={{ ...c, title: c.sub ?? c.title }} sub={airs(c)} /></li>
              {/each}
            </ul>
          </section>
        {/if}
      </div>
    {/if}

    {#each t.more ?? [] as row (row.id)}<CardShelf {row} />{/each}
  </div>
  <CopySheet bind:open={copies} page={t} onplay={() => start()} />
  {#if !show}
    <SubtitleSheet bind:open={subtitles} key={t.title.key} title={t.card.title} source={copy?.source} />
  {/if}
{:else if page.error}
  <EmptyState
    title={page.error.status === 404 ? 'Title not found' : "Couldn't load this page"}
    say={page.error.status === 404
      ? 'Your provider may have removed it, or the link is out of date.'
      : page.error.message}
    icon={page.error.status === 404 ? 'movies' : 'refresh'}
  >
    {#if page.error.status !== 404}<Button kind="primary" onclick={() => void page.refresh()}>Try again</Button>{/if}
    <Button href={router.href('search')}>Search</Button>
  </EmptyState>
{:else}
  <div class={['wait', { phone }]} aria-busy="true">
    <p class="t-display"><Skeleton w="min(24rem, 80%)" /></p>
    <p class="t-label"><Skeleton w="14rem" /></p>
    <p class="t-body"><Skeleton w="min(38rem, 100%)" /><Skeleton w="min(34rem, 90%)" /><Skeleton w="22rem" /></p>
    <Skeleton kind="cell" w="12rem" h="3rem" />
  </div>
{/if}

<style>
  /* The buttons may run past the column of text: one line of them reads better than two. */
  .do,
  .how {
    width: max-content;
    max-width: calc(100vw - 2 * var(--gutter));
  }
  .do,
  .side,
  .how {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
  }
  .how {
    gap: var(--s4) var(--s8);
    min-height: 3.5rem; /* what a movie on its way in needs, so nothing below moves when it starts */
  }
  /* The words line up with the text above; the ground of a quiet button hangs out to the left. */
  .how > :global(.quiet) {
    margin-left: calc(-1 * var(--s12));
  }
  .how > :global(.quiet ~ .quiet) {
    margin-left: 0;
  }
  /* What the version is and the way to the others stand under each other where one line has no room for both. */
  .how > :global(.copy) {
    flex-shrink: 1;
    min-width: 0;
    padding-block: var(--s4);
    white-space: normal;
    text-align: start;
  }
  .how > :global(.copy .cut) {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--s8);
    white-space: normal;
  }
  .told {
    width: 100%;
    max-width: 40rem;
    order: 1;
    text-wrap: pretty;
  }
  /* What it speaks stands over the copy that will play, a line of its own. */
  .how > .spoken {
    order: -1;
    flex-basis: 100%;
    max-width: none;
  }
  /* Beside the watchlist a drawing is enough; the words are there for a screen reader, and on a phone under the drawing. */
  .side > :global(.say) {
    width: calc(var(--control) + 0.5rem);
    padding: 0;
    gap: 0;
  }
  .side > :global(.say) :global(.words) {
    position: absolute;
    overflow: hidden;
    clip-path: inset(50%);
    width: 1px;
    height: 1px;
    white-space: nowrap;
  }
  .link {
    min-height: 1.75rem;
    text-decoration: underline;
    text-decoration-color: var(--line-2);
    text-underline-offset: 0.25em;
  }
  .below {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s48);
  }
  .about {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(20rem, 100%), 1fr));
    gap: var(--s32) var(--s48);
  }
  .about section {
    display: grid;
    align-content: start;
    gap: var(--s12);
  }
  .about ul {
    margin-inline: calc(-1 * var(--s8));
  }
  .old {
    margin-bottom: var(--s16);
  }
  .wait {
    display: grid;
    align-content: end;
    gap: var(--s16);
    min-height: 24rem;
  }
  .wait.phone {
    min-height: 26rem;
  }
  @media (max-width: 639px) {
    :global(:root:not([data-tv])) .do,
    :global(:root:not([data-tv])) .how {
      width: 100%;
    }
    :global(:root:not([data-tv])) .do > :global(.main) {
      width: 100%;
      justify-content: center;
    }
    /* What can be done with it, four to a row: a drawing with its word under it. */
    :global(:root:not([data-tv])) .side {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(5.25rem, 1fr));
      gap: 0;
      width: 100%;
    }
    :global(:root:not([data-tv])) .side > :global(.say) {
      width: auto;
    }
    :global(:root:not([data-tv])) .side > :global(.say) :global(.words) {
      position: static;
      overflow: visible;
      clip-path: none;
      width: auto;
      height: auto;
    }
    :global(:root:not([data-tv])) .side > :global(.button) {
      flex-direction: column;
      gap: 0.375rem;
      min-height: 4rem;
      padding: var(--s8) 0;
      background: none;
      color: var(--ink-1);
    }
    /* Four to a row leave no room for "More like this" on one line: the word goes to a second one and is never cut. */
    :global(:root:not([data-tv])) .side > :global(.button .cut) {
      white-space: normal;
      text-align: center;
    }
    :global(:root:not([data-tv])) .side > :global(.button[aria-pressed='true']) {
      background: var(--glass-2);
    }
    :global(:root:not([data-tv])) .how {
      flex-direction: column;
      flex-wrap: nowrap; /* wrapped, the sentence about the line starts a second column off the screen */
      align-items: flex-start;
      gap: 0;
    }
    :global(:root:not([data-tv])) .how > :global(.quiet ~ .quiet) {
      margin-left: calc(-1 * var(--s12));
    }
  }
  /* Large text on a phone: each keeps the height of its words. Squeezed, the version's lines lie over the next button. */
  @media (max-width: 18rem) {
    :global(:root:not([data-tv])) .how > :global(*) {
      flex-shrink: 0;
    }
  }
</style>
