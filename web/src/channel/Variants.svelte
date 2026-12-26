<script lang="ts">
  import { invalidate, notices, session, type ChannelDetail } from '../lib/api';
  import type { Variant } from '../lib/api/model';
  import { many } from '../lib/format/words';
  import { claimWords, pictureWords } from '../lib/guide/picture';
  import { cardOf } from '../lib/guide/programs.svelte';
  import { play } from '../lib/actions';
  import { Button, IconButton, menu } from '../lib/ui';
  import SameAs from './SameAs.svelte';
  import { later } from '../lib/api/later';

  /** The rows behind one channel: what each says it is, what it turned out to be, and which one to try first. */
  interface Props {
    c: ChannelDetail;
    onplay: () => void;
  }
  let { c, onplay }: Props = $props();
  const adult = $derived(!session.kid);
  const variants = $derived([...c.channel.variants].sort((a, b) => a.rank - b.rank));
  const on = $derived({ key: c.card.key, name: c.card.title, logo: c.card.logo, plate: c.card.plate, hue: c.card.hue });

  let asked = $state<string | null | undefined>();
  const first = $derived(asked === undefined ? c.first : (asked ?? undefined));
  async function choose(source: string | undefined) {
    const before = asked;
    asked = source ?? null;
    try {
      await later.setFirst(c.card.key, source);
      invalidate(`channel/${c.card.key}`);
    } catch (err) {
      asked = before;
      notices.fail(err);
    }
  }

  let same = $state(false);
  async function apart(v: Variant) {
    try {
      await later.regroup('channels', { source: v.source, verb: 'apart' });
      invalidate('channel', 'guide', 'scopes', 'home', 'search');
      notices.say(`${v.rawName} will stand on its own from now on.`, {
        action: {
          label: 'Undo',
          run: () =>
            void later
              .regroup('channels', { source: v.source, verb: 'join', key: c.card.key })
              .then(() => invalidate('channel', 'guide', 'scopes', 'home', 'search'))
              .catch((e: unknown) => notices.fail(e)),
        },
      });
    } catch (err) {
      notices.fail(err);
    }
  }
  const more = (v: Variant, at: Element) =>
    menu.open(
      [
        { label: 'Watch this one', icon: 'play', run: () => watch(v) },
        adult &&
          variants.length > 1 && {
            label: 'Not the same channel',
            icon: 'close',
            note: 'Takes it out and gives it a place of its own',
            run: () => void apart(v),
          },
        adult && {
          label: 'Same as another channel',
          icon: 'plus',
          note: 'Moves all of these there',
          run: () => (same = true),
        },
      ],
      { at, title: v.rawName },
    );
  function watch(v: Variant) {
    onplay();
    play({ key: c.card.key, source: v.source }, cardOf(on));
  }
</script>

<div
  class="all"
  role={adult && variants.length > 1 ? 'radiogroup' : undefined}
  aria-label="Which one to try first"
  data-nav="grid"
>
  {#if variants.length > 1}
    <p class="t-small ink-2">
      {adult
        ? 'The provider lists this channel more than once. We try the one with the best picture first, unless you choose.'
        : 'The provider lists this channel more than once.'}
    </p>
  {/if}
  {#if adult && variants.length > 1}
    <button type="button" class="one auto" role="radio" aria-checked={!first} onclick={() => void choose(undefined)}>
      <span class="dot"></span><span class="t-label">Whichever looks best</span>
    </button>
  {/if}
  {#each variants as v (v.source)}
    <div class="line">
      <button
        type="button"
        class="one"
        role={adult && variants.length > 1 ? 'radio' : undefined}
        aria-checked={adult && variants.length > 1 ? first === v.source : undefined}
        onclick={() => (adult && variants.length > 1 ? void choose(v.source) : watch(v))}
      >
        {#if adult && variants.length > 1}<span class="dot"></span>{/if}
        <span class="words">
          <span class="t-label">
            {v.label || 'Only one'}<span class="is t-small">{pictureWords(v, c.measured?.[v.source])}</span>
          </span>
          <span class="t-small ink-3 raw">{v.rawName}</span>
          {#if v.catchup}<span class="t-small ink-2">Plays back the last {many(v.catchup, 'day')}</span>{/if}
        </span>
      </button>
      <IconButton icon="play" label="Watch this one" size="s" onclick={() => watch(v)} />
      <IconButton icon="more" label="More about {claimWords(v)}" size="s" onclick={(e) => more(v, e.currentTarget)} />
    </div>
  {/each}
  {#if adult && variants.length === 1}
    <Button kind="quiet" size="s" icon="plus" onclick={() => (same = true)}>Same as another channel</Button>
  {/if}
</div>
<SameAs bind:open={same} {c} />

<style>
  .all {
    display: grid;
    justify-items: start;
    gap: 1px;
  }
  .all > p {
    margin-bottom: var(--s8);
  }
  .line {
    display: flex;
    align-items: center;
    width: calc(100% + var(--s16));
    margin: 0 calc(-1 * var(--s8));
    border-radius: var(--round);
  }
  .one {
    display: flex;
    align-items: baseline;
    flex: 1;
    gap: var(--s12);
    min-width: 0;
    padding: 0.5rem var(--s8);
    border-radius: var(--round);
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .auto {
    margin: 0 calc(-1 * var(--s8));
  }
  .dot {
    flex: none;
    width: 1rem;
    height: 1rem;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--ink-3);
    transform: translateY(0.1875rem);
  }
  [aria-checked='true'] .dot {
    box-shadow: inset 0 0 0 0.3125rem var(--ink-1);
  }
  .words {
    display: grid;
    gap: 0.0625rem;
    min-width: 0;
  }
  .is {
    margin-left: 0.5rem;
    color: var(--ink-2);
  }
  .raw {
    overflow-wrap: anywhere;
  }
  @media (hover: hover) {
    .line:hover,
    .auto:hover {
      background: var(--glass-2);
    }
  }
</style>
