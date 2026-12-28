<script lang="ts">
  import { tick } from 'svelte';
  import { pressPlay, watchHref } from '../../lib/actions';
  import { data, marks, notices, type Card } from '../../lib/api';
  import { look } from '../../lib/look.svelte';
  import { finder } from '../../lib/search/finder.svelte';
  import { recent } from '../../lib/search/recent.svelte';
  import { Button, contextMenu, Icon, IconButton, Plate, RowCard, type MenuItems } from '../../lib/ui';
  import { cardMenu } from '../../lib/menus';
  import { viewEvent } from '../../lib/ui';
  import RowTools from './RowTools.svelte';

  /** Before a word is typed: what was looked for last, what is watched most, and what this field understands. */
  let { ondone }: { ondone: () => void } = $props();
  const home = data.home();
  const row = (id: string) => home.data?.rows.find((r) => r.id === id)?.cards ?? [];
  const phone = $derived(look.frame === 'phone');
  const channels = $derived(
    row('favorites')
      .filter((c) => !marks.hidden(c.key))
      .slice(0, phone ? 6 : 9),
  );
  const going = $derived(
    row('continue')
      .filter((c) => !marks.removed(c.key))
      .slice(0, phone ? 3 : 4),
  );

  /** Things that work, taken from what this house really has. */
  const tries = $derived.by((): { q: string; say: string }[] => {
    // A followed team's game stands in the row of what is on for them, not among the others.
    const game = [...row('on-for-you'), ...row('tonight')].find((c) => c.kind === 'event');
    const side = game && viewEvent(game).sides?.[0];
    const film = row('new-films').find((c) => c.title.split(' ').length > 2);
    const word = film?.title.split(/\s+/).slice(-1)[0]?.toLowerCase();
    const numbered = channels.find((c) => c.number);
    const out: { q: string; say: string }[] = [];
    if (side) out.push({ q: side, say: 'A team shows its upcoming games' });
    if (word) out.push({ q: word, say: 'Part of a title works' });
    if (numbered)
      out.push({ q: String(numbered.number), say: `A channel number goes to it: this is ${numbered.title}` });
    if (!look.touch && !look.tv) out.push({ q: '>', say: 'Commands for the sleep timer, theme and guide' });
    return out;
  });
  function ask(q: string) {
    finder.type(q);
    document.querySelector<HTMLInputElement>('input[name=q]')?.focus();
  }
  let searches = $state<HTMLElement>();
  /** With a way back, and the focus on the neighbor of what went, or in the field when that was the last. */
  async function forget(q: string): Promise<void> {
    const before = recent.list;
    const at = before.indexOf(q);
    recent.remove(q);
    notices.say(`Removed “${q}” from recent searches.`, {
      action: { label: 'Undo', run: () => recent.restore(before) },
    });
    await tick();
    const left = searches?.querySelectorAll<HTMLElement>('.ask') ?? [];
    (left[Math.min(at, left.length - 1)] ?? document.querySelector<HTMLInputElement>('input[name=q]'))?.focus();
  }
  const recentMenu = (q: string): MenuItems => [
    { label: 'Search', icon: 'search', run: () => ask(q) },
    { label: 'Remove from recent searches', icon: 'close', run: () => void forget(q) },
  ];
  function press(c: Card, e: MouseEvent) {
    pressPlay(c, e);
    if (e.defaultPrevented) ondone();
  }
</script>

<div class="start">
  {#if channels.length}
    <section aria-labelledby="s-channels">
      <header><h2 id="s-channels" class="t-head">Channels you watch</h2></header>
      <div class="plates" data-nav="grid">
        {#each channels as c (c.key)}
          <a
            href={watchHref(c.key)}
            onclick={(e) => press(c, e)}
            {@attach contextMenu(
              () => cardMenu(c),
              () => c.title,
            )}
          >
            <Plate name={c.title} logo={c.logo} plate={c.plate} hue={c.hue} width={phone ? 5.5 : 6} />
            <span class="t-small cut-2">{c.title}</span>
          </a>
        {/each}
      </div>
    </section>
  {/if}
  <div class="cols">
    <div class="col">
      {#if recent.list.length}
        <section data-nav="list" aria-labelledby="s-recent" bind:this={searches}>
          <header>
            <h2 id="s-recent" class="t-head">Recent searches</h2>
            <Button kind="quiet" size="s" onclick={() => recent.clear()}>Clear</Button>
          </header>
          {#each recent.list.slice(0, 5) as q (q)}
            <div class="line">
              <button
                type="button"
                class="ask t-label"
                onclick={() => ask(q)}
                {@attach contextMenu(
                  () => recentMenu(q),
                  () => q,
                )}
              >
                <Icon name="clock" size={1.125} /><span class="cut">{q}</span>
              </button>
              <IconButton
                icon="close"
                label="Remove {q} from recent searches"
                size="s"
                tabindex={-1}
                onclick={() => void forget(q)}
              />
            </div>
          {/each}
        </section>
      {/if}
      <section data-nav="list" aria-labelledby="s-try">
        <header><h2 id="s-try" class="t-head">Try searching for</h2></header>
        {#each tries as t (t.q)}
          <button type="button" class="ask" onclick={() => ask(t.q)}>
            <span class="q t-label cut">{t.q}</span><span class="say t-small ink-2">{t.say}</span>
          </button>
        {/each}
      </section>
    </div>
    {#if going.length}
      <section data-nav="list" aria-labelledby="s-going">
        <header><h2 id="s-going" class="t-head">Continue watching</h2></header>
        {#each going as c (c.key)}
          <RowCard card={c} shape="wide">{#snippet trailing()}<RowTools card={c} />{/snippet}</RowCard>
        {/each}
      </section>
    {/if}
  </div>
</div>

<style>
  .start,
  .col {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--s24) var(--s32);
    align-items: start;
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 2rem;
    padding: 0 0 0 var(--s8);
  }
  .line {
    display: flex;
    align-items: center;
    padding-right: var(--s8);
    border-radius: var(--round);
  }
  .line > :global(.ib) {
    visibility: hidden;
  }
  .ask {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s12);
    width: 100%;
    min-width: 0;
    min-height: calc(var(--control) + 0.125rem);
    padding: 0 var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .ask > :global(svg) {
    color: var(--ink-3);
  }
  /* In TV mode a column holds half as many letters: what explains wraps there. */
  .say {
    min-width: 0;
    text-align: left;
  }
  .q {
    flex: none;
    max-width: 45%;
    padding: 0.1875rem 0.5rem;
    border-radius: 6px;
    background: var(--glass-3);
  }
  .plates {
    display: grid;
    grid-template-columns: repeat(auto-fill, 6rem);
    justify-content: space-between;
    gap: var(--s12) var(--s8);
    padding: var(--s4) var(--s8);
  }
  /* TV text is half as large again while a plate is not: a name like "Grandstand" needs the wider column. */
  :global(:root[data-tv]) .plates {
    grid-template-columns: repeat(auto-fill, 8rem);
  }
  .plates a {
    display: grid;
    gap: 0.375rem;
    border-radius: var(--tube-s);
    -webkit-touch-callout: none;
  }
  @media (hover: hover) {
    .line:hover,
    .ask:hover {
      background: var(--glass-2);
    }
    .line:hover > :global(.ib) {
      visibility: visible;
    }
  }
  @media (hover: none) {
    .line > :global(.ib) {
      visibility: visible;
    }
  }
  /* One column on a phone, and where large text leaves two of them a few letters each. */
  @media (max-width: 699px), (max-width: 43rem) {
    :global(:root:not([data-tv])) .cols {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 699px) {
    .plates {
      grid-template-columns: repeat(3, 1fr);
      justify-items: start;
    }
  }
  /* Large text on a narrow phone: as many plates to a row as fit, and what was searched for takes its lines. */
  @media (max-width: 19rem) {
    .plates {
      grid-template-columns: repeat(auto-fill, minmax(5.5rem, 1fr));
    }
    header {
      flex-wrap: wrap;
    }
    .ask {
      flex-wrap: wrap;
      text-align: left;
    }
    .line .ask > :global(svg) {
      display: none;
    }
    .ask > .cut {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .q {
      max-width: 100%;
    }
  }
</style>
