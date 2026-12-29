<script lang="ts">
  import { data, invalidate, notices, session, type Card, type CopyLine, type TitlePage } from '../../lib/api';
  import { langName } from '../../lib/format/langs';
  import { facts } from '../../lib/format/words';
  import { Button, EmptyState, Field, Icon, IconButton, menu, Pending, Poster, Sheet, Skeleton } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { router } from '../../router';
  import { later } from '../../lib/api/later';
  import { onceSo, read, standsWhile } from '../../lib/holds.svelte';

  /**
   * Every version the provider has of one title, side by side: what is in it, and whether this device plays it as it is. The words are the
   * server's. Pressing one plays it and keeps it for this title. This is also where an adult puts right what the curator put together.
   */
  interface Props {
    open: boolean;
    page: TitlePage;
    /** Plays the title, now that the copy has been chosen. */
    onplay: () => void;
  }
  let { open = $bindable(), page, onplay }: Props = $props();
  const key = $derived(page.title.key);
  const show = $derived(page.card.kind === 'show');
  const noun = $derived(show ? 'show' : 'movie');
  const adult = $derived(!session.kid);
  const picked = $derived(page.copies.find((c) => c.picked));
  /** By language, in the order they would be played in. */
  const groups = $derived.by(() => {
    const by = new Map<string, CopyLine[]>();
    for (const c of page.copies) by.set(c.lang ?? '', [...(by.get(c.lang ?? '') ?? []), c]);
    return [...by].map(([lang, list]) => ({ name: lang ? langName(lang) : 'Unknown language', list }));
  });
  const marks = (c: CopyLine) =>
    [
      c.inHouse ? 'Saved on server' : '',
      c.slow ? 'The provider may be too slow for it' : '',
      c.theater ? 'Recorded in a movie theater' : '',
    ].filter(Boolean);

  let joining = $state(false);
  let q = $state('');
  const found = $derived(joining && q.trim().length > 1 ? data.search(q.trim(), true) : undefined);
  const others = $derived(
    (found?.data?.groups ?? [])
      .filter((g) => g.id === (show ? 'shows' : 'films'))
      .flatMap((g) => g.cards)
      .filter((c) => c.key !== key)
      .slice(0, 8),
  );
  $effect(() => {
    if (open) return;
    joining = false;
    q = '';
  });

  let busy = $state(false);
  const pending = new Pending();
  const choose = (source: string | undefined, then?: () => void) => pending.track(send(source, then));
  async function send(source: string | undefined, then?: () => void): Promise<boolean> {
    busy = true;
    try {
      await later.pickCopy(key, source);
      invalidate(`title/${key}`);
      then?.();
      return true;
    } catch (err) {
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
  // Also the one marked as picked is written: another device may have picked another since this page was read, and
  // what plays is what the server has picked.
  const take = (c: CopyLine) =>
    void choose(c.source, () => {
      open = false;
      onplay();
    });
  /** `stands`: what the sentence says is still so, by what is read; somebody else may put it otherwise. */
  interface Correction {
    run: () => Promise<unknown>;
    say: string;
    back: () => Promise<unknown>;
    stands: () => boolean | undefined;
  }
  const correct = (what: Correction) => pending.track(regrouped(what));
  async function regrouped({ run, say, back, stands }: Correction): Promise<boolean> {
    const old = () => void invalidate('title', 'browse', 'shelves', 'search', 'home');
    const about = [`regroup/${key}`];
    notices.withdraw(about);
    busy = true;
    try {
      await run();
      old();
      const note = notices.say(say, {
        kind: 'good',
        about,
        action: { label: 'Undo', run: () => void back().then(old, (e: unknown) => notices.fail(e)) },
      });
      standsWhile(note, onceSo(stands));
      return true;
    } catch (err) {
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
  const regroup = (c: CopyLine, verb: string, to?: string) =>
    later.regroup('titles', { source: c.source, verb, ...(to ? { key: to } : {}) });
  async function join(to: Card) {
    const all = page.copies;
    const from = key;
    const done = await correct({
      run: () => Promise.all(all.map((c) => regroup(c, 'join', to.key))),
      say: `Merged into ${to.title}.`,
      back: () => Promise.all(all.map((c) => regroup(c, 'join', from))),
      stands: () => read(data.title(to.key), (now) => all.every((c) => now.copies.some((x) => x.source === c.source))),
    });
    if (!done) return;
    open = false;
    router.go(router.href('title', { key: to.key }), { replace: true });
  }
  function more(c: CopyLine, at: Element) {
    const [from, what] = [key, noun];
    menu.open(
      [
        {
          label: `Split into a separate ${what}`,
          icon: 'close',
          note: 'This version gets its own page',
          run: () =>
            void correct({
              run: () => regroup(c, 'apart'),
              say: `“${c.rawName}” is now a separate ${what}.`,
              back: () => regroup(c, 'join', from),
              stands: () => read(data.title(from), (now) => !now.copies.some((x) => x.source === c.source)),
            }),
        },
      ],
      { at, title: c.label },
    );
  }
</script>

<Sheet
  bind:open
  title={joining ? `Merge with another ${noun}` : 'Versions'}
  size={joining ? 'm' : 'l'}
  settle={pending.settle}
>
  {#if joining}
    <div class="join">
      <p class="t-body ink-2">
        Find the {noun} these belong with. Its versions move there for everyone, and Undo brings them back.
      </p>
      <Field bind:value={q} label="Name" quiet icon="search" clear placeholder="Name of the other {noun}" autofocus />
      <ul data-nav="list">
        {#each others as c (c.key)}
          <li>
            <button type="button" class="other" disabled={busy} onclick={() => void join(c)}>
              <span class="small"><Poster card={c} width={40} /></span>
              <span class="what">
                <span class="t-label cut">{c.title}</span><span class="t-small ink-2 num">{facts(c)}</span>
              </span>
            </button>
          </li>
        {:else}
          {#if found?.data}<EmptyState
              small
              title="No matches"
              say="Try fewer letters, or its name in another language."
            />
          {:else if found?.error}
            <Unread title="Search failed" why={found.error.message} busy={found.busy} again={() => found.refresh()} />
          {:else if found}<Skeleton w="60%" />{/if}
        {/each}
      </ul>
    </div>
  {:else}
    <p class="lead t-body ink-2">
      {show ? 'What most episodes of each version have.' : 'What is in each version.'} Choose one to play it and keep it for
      this {noun}.
      {#if page.looking}<span role="status">Still checking some of them.</span>{/if}
    </p>
    {#each groups as g (g.name)}
      <section aria-label={g.name}>
        {#if groups.length > 1}<h3 class="t-label ink-2">{g.name}</h3>{/if}
        <ul data-nav="list">
          {#each g.list as c (c.source)}
            <li data-nav="row" class={{ on: c.best }}>
              <button
                type="button"
                class="copy"
                aria-pressed={!!c.best}
                data-autofocus={c.best ? '' : undefined}
                disabled={busy}
                onclick={() => take(c)}
              >
                <span class="head">
                  <span class="t-label num">
                    {#if c.best}<Icon name="check" size={1.125} />{/if}{c.line || 'Not checked yet'}
                  </span>
                  {#if c.here}<span class={['t-label', 'here', c.way]}>{c.here}</span>{/if}
                </span>
                {#if c.best}
                  <!-- Nothing need be playing: this is the one Play takes. Where they chose it, the reason says so itself. -->
                  <span class="t-small ink-2">{c.way === 'no' || c.picked ? '' : 'Selected by default. '}{c.why}</span>
                {/if}
                {#if c.labelled}<span class="t-small">{c.labelled}, but the audio found is {g.name}.</span>{/if}
                <span class="grid t-small num">
                  <span><span class="ink-3">Video</span>{c.picture}</span>
                  <span><span class="ink-3">Audio</span>{c.sound}</span>
                  <span><span class="ink-3">Subtitles</span>{c.words}</span>
                  {#if c.size}<span><span class="ink-3">Size</span>{c.size}</span>{/if}
                </span>
                <span class="t-small ink-3 raw">
                  {#each marks(c) as m (m)}<span class="ink-2 mark">{m}.</span>{/each}{c.rawName}
                </span>
              </button>
              {#if adult && page.copies.length > 1}
                <IconButton icon="more" label="More for {c.label}" onclick={(e) => more(c, e.currentTarget)} />
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
  {#snippet actions()}
    {#if joining}<Button onclick={() => (joining = false)}>Back to versions</Button>
    {:else}
      {#if picked}<Button {busy} onclick={() => void choose(undefined)}>Use automatic selection</Button>{/if}
      {#if adult}<Button kind="quiet" onclick={() => (joining = true)}>Merge with another {noun}</Button>{/if}
    {/if}
  {/snippet}
</Sheet>

<style>
  .lead {
    margin-bottom: var(--s16);
  }
  section + section {
    margin-top: var(--s24);
  }
  h3 {
    margin-bottom: var(--s4);
  }
  section ul {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    margin-inline: calc(-1 * var(--s12));
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: var(--s4);
    border-radius: var(--round);
  }
  li > :global(.ib) {
    margin-top: var(--s4);
  }
  .on {
    background: var(--glass-2);
  }
  .copy {
    display: grid;
    flex: 1;
    gap: var(--s8);
    min-width: 0;
    padding: var(--s12);
    border-radius: var(--round);
    text-align: left;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--s4) var(--s16);
  }
  .head > :first-child {
    display: inline-flex;
    align-items: center;
    gap: var(--s8);
  }
  .here {
    color: var(--ink-2);
  }
  .here.as-is {
    color: var(--ink-1);
  }
  .here.no {
    color: var(--warn);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(13rem, 100%), 1fr));
    gap: var(--s4) var(--s16);
  }
  .grid > span {
    display: grid;
  }
  .raw {
    overflow-wrap: anywhere;
  }
  .mark {
    margin-right: var(--s4);
  }
  .other {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--s12);
    min-width: 0;
    padding: var(--s8) var(--s12);
    border-radius: var(--round);
  }
  .what {
    display: grid;
    flex: 1;
    gap: 0.1875rem;
    min-width: 0;
  }
  .small {
    flex: none;
    width: 2.25rem;
  }
  .join {
    display: grid;
    gap: var(--s16);
    min-height: 22rem;
    align-content: start;
  }
  .join ul {
    margin-inline: calc(-1 * var(--s12));
  }
  /* Large text on a phone: the button stops growing, so that the version keeps its width. */
  @media (max-width: 18rem) {
    li > :global(.ib) {
      max-width: max(44px, 13vw);
    }
    .grid > span,
    .head > span {
      overflow-wrap: anywhere;
    }
  }
  @media (hover: hover) {
    .copy:hover,
    .other:hover {
      background: var(--glass-3);
    }
  }
</style>
