<script lang="ts">
  import { data, marks, session } from '../lib/api';
  import { calledOf } from '../lib/format/words';
  import { clockTime } from '../lib/format/time';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { Button, Icon, IconButton, menu } from '../lib/ui';
  import { help, moreMenu } from './more';
  import { canRecord, partOnly, recordMenu, running } from './record.svelte';
  import { stage } from './stage.svelte';
  import { playPause, skip } from './surface';
  import Volume from './Volume.svelte';

  /** The controls, in the two shapes they come in: one row over a picture, or a block under it. */
  interface Props {
    part: 'transport' | 'tools';
    /** Under the picture of an upright phone: larger, with words. */
    block?: boolean;
  }
  let { part, block = false }: Props = $props();

  const card = $derived(player.card);
  const live = $derived(player.isLive);
  const going = $derived(player.status === 'playing' || player.status === 'waiting' || player.status === 'tuning');
  const episode = $derived(card?.kind === 'episode');
  const channel = $derived(card?.kind === 'channel');
  const small = $derived(look.frame === 'phone');
  const ready = $derived(!!player.session && !player.tune && player.status !== 'failed');
  const over = $derived(session.features?.catchup && !!player.live?.catchup);
  /** The program that is on can be seen from its start: it is on the reel, or the provider keeps it. */
  const fromStart = $derived(
    live && player.program && player.live
      ? player.program.s >= player.live.windowStart - 10 || over
        ? player.program
        : undefined
      : undefined,
  );
  const recordings = data.recordings();
  const rec = $derived(live ? running(recordings.data) : undefined);
  /** A stretch of the program is no recording of it: the button is not lit for that. */
  const stretch = $derived(!!rec && partOnly(rec));
  const fav = $derived(card ? (channel ? marks.fav(card) : marks.listed(card)) : false);
  const listKey = $derived(episode ? card!.key.split('/')[0]! : card?.key);
  function star() {
    if (!card || !listKey) return;
    if (channel) marks.setFavorite(card.key, !fav, card.title);
    else marks.setListed(listKey, !fav, card.title);
  }
  const at = (e: Event) => e.currentTarget as Element;
</script>

{#snippet tool(
  icon: import('../lib/ui').IconName,
  label: string,
  word: string,
  hint: string,
  run: (e: MouseEvent) => void,
  opts: { pressed?: boolean; lit?: boolean; part?: boolean; disabled?: boolean } = {},
)}
  {#if block}
    <button
      type="button"
      class={['tool', { lit: opts.lit, part: opts.part }]}
      disabled={opts.disabled}
      aria-label={label}
      onclick={run}
    >
      <span class="face"><Icon name={icon} size={1.5} /></span><span class="t-small">
        {word}
      </span>
    </button>
  {:else}
    <IconButton
      {icon}
      {label}
      {hint}
      kind="bare"
      class={{ lit: opts.lit, part: opts.part }}
      pressed={opts.pressed}
      disabled={opts.disabled}
      onclick={run}
    />
  {/if}
{/snippet}

{#if part === 'transport'}
  <div class={['transport', { block }]} data-nav="row">
    {#if block && (episode || channel)}
      <IconButton
        icon={channel ? 'down' : 'prev'}
        label={channel ? 'Channel down' : 'Previous episode'}
        kind="bare"
        size="l"
        disabled={!channel && !player.prev}
        onclick={() => (channel ? player.zap(-1) : player.playPrev())}
      />
    {/if}
    {#if !block}
      <IconButton
        icon={going ? 'pause' : 'play'}
        label={going ? 'Pause' : 'Play'}
        hint="k"
        kind="bare"
        size="l"
        data-autofocus
        data-fk="play"
        onclick={playPause}
      />
    {/if}
    <IconButton
      icon="back10"
      n={session.prefs.skipBack}
      label="Back {session.prefs.skipBack} seconds"
      hint="j"
      kind="bare"
      size={block ? 'l' : 'm'}
      disabled={!ready}
      onclick={() => skip(-1)}
    />
    {#if block}
      <button type="button" class="main" aria-label={going ? 'Pause' : 'Play'} onclick={() => player.toggle()}>
        <Icon name={going ? 'pause' : 'play'} size={2.25} />
      </button>
    {/if}
    <IconButton
      icon="ahead30"
      n={session.prefs.skipAhead}
      label="Ahead {session.prefs.skipAhead} seconds"
      hint="l"
      kind="bare"
      size={block ? 'l' : 'm'}
      disabled={!ready || player.atEdge}
      onclick={() => skip(1)}
    />
    {#if block && (episode || channel)}
      <IconButton
        icon={channel ? 'up' : 'next'}
        label={channel ? 'Channel up' : 'Next episode'}
        kind="bare"
        size="l"
        disabled={!channel && !player.next}
        onclick={() => (channel ? player.zap(1) : player.playNext())}
      />
    {/if}
    {#if !block}
      {#if fromStart && !small}
        <IconButton
          icon="restart"
          label="Watch {fromStart.t} from the beginning"
          kind="bare"
          disabled={!ready}
          onclick={() => player.seek(fromStart.s + 1)}
        />
      {/if}
      {#if channel}
        <IconButton icon="down" label="Channel down" hint="ArrowDown" kind="bare" onclick={() => player.zap(-1)} />
        <IconButton icon="up" label="Channel up" hint="ArrowUp" kind="bare" onclick={() => player.zap(1)} />
      {:else if episode}
        {#if player.prev}<IconButton
            icon="prev"
            label="Previous episode"
            kind="bare"
            onclick={() => player.playPrev()}
          />{/if}
        {#if player.next}<IconButton
            icon="next"
            label="Next episode"
            hint="n"
            kind="bare"
            onclick={() => player.playNext()}
          />{/if}
      {/if}
      {#if !look.tv && !look.touch}<Volume />{/if}
    {/if}
  </div>
{:else}
  <div class={['tools', { block }]} data-nav="row">
    {#if !block && (channel || card?.kind === 'event')}
      <Button
        kind="over"
        icon="channels"
        aria-label="Channel list"
        pressed={stage.panel === 'strip'}
        onclick={() => stage.toggle('strip')}
      >
        Channels
      </Button>
    {:else if !block && episode}
      <Button kind="over" icon="shows" aria-label="All episodes" onclick={() => stage.toggle('episodes')}>
        Episodes
      </Button>
    {/if}
    {@render tool('captions', 'Subtitles and audio', 'Subtitles', 'c', () => stage.toggle('tracks'), {
      pressed: player.textNow >= 0,
      disabled: !player.session,
    })}
    {@render tool(
      'quality',
      channel || card?.kind === 'event' ? 'Quality and feeds' : 'Quality and versions',
      'Quality',
      'q',
      () => stage.toggle('quality'),
      {
        disabled: !player.session,
      },
    )}
    {#if canRecord()}
      {@render tool(
        'record',
        stretch
          ? 'Record. Part is being recorded'
          : rec
            ? rec.since
              ? // By its booking, and when it ends: the words of the lamp.
                `Recording ${rec.part ? 'part: ' : ''}${rec.card.title} until ${clockTime(rec.until!, session.prefs.clock24)}`
              : `Waiting to record ${calledOf(rec.card, session.prefs.clock24)}`
            : 'Recording options',
        rec && !stretch ? (rec.since ? 'Recording' : 'Waiting') : 'Record',
        'r',
        (e) => menu.open(recordMenu(rec), { at: at(e), title: 'Recording options' }),
        { lit: !!rec && !stretch, part: stretch },
      )}
    {/if}
    {#if channel || card?.kind === 'film' || episode}
      {@render tool(
        channel ? (fav ? 'starOn' : 'star') : fav ? 'check' : 'plus',
        channel
          ? fav
            ? 'Remove from favorites'
            : 'Add to favorites'
          : fav
            ? 'Remove from watchlist'
            : 'Add to watchlist',
        channel ? 'Favorite' : 'Watchlist',
        channel ? 'b' : 's',
        star,
        { pressed: fav },
      )}
    {/if}
    {@render tool('more', 'More', 'More', '', (e) => moreMenu(at(e), help))}
    {#if !block && player.canFull && !look.tv}
      <IconButton
        icon={player.isFull ? 'unfull' : 'full'}
        label={player.isFull ? 'Exit full screen' : 'Full screen'}
        hint="f"
        kind="bare"
        onclick={() => void player.toggleFull()}
      />
    {/if}
  </div>
{/if}

<style>
  .transport,
  .tools {
    display: flex;
    align-items: center;
    gap: var(--s4);
    color: var(--over-ink);
  }
  .tools {
    justify-content: flex-end;
  }
  .tools > :global(.button) {
    margin-right: var(--s8);
  }
  .transport :global(.ib:not(:disabled):hover),
  .tools > :global(.ib:not(:disabled):hover) {
    background: var(--over-far);
  }
  @media (hover: none) {
    .transport :global(.ib:not(:disabled):hover),
    .tools > :global(.ib:not(:disabled):hover) {
      background: none;
    }
  }
  /* The lamp is for the air and for recording: this is one of the two. */
  .tools :global(.lit),
  .tool.lit {
    color: var(--lamp);
  }
  /* Only a stretch of the program is being recorded: the ring of a part, as the guide marks it. */
  .face {
    position: relative;
  }
  .tools :global(.ib.part)::after,
  .tool.part .face::after {
    content: '';
    position: absolute;
    top: 0.375rem;
    right: 0.375rem;
    width: 0.5625rem;
    height: 0.5625rem;
    border-radius: 50%;
    box-shadow: inset 0 0 0 2px var(--lamp);
  }
  .tool.part .face::after {
    right: calc(50% - 1.125rem);
  }

  .transport.block {
    justify-content: space-between;
    max-width: 24rem;
    width: 100%;
    margin: 0 auto;
  }
  .main {
    display: grid;
    place-items: center;
    width: 4.5rem;
    height: 4.5rem;
    border-radius: 1.5rem;
    corner-shape: squircle;
    background: var(--ink-1);
    color: var(--on-ink);
    transition: transform var(--quick) var(--ease);
  }
  .main:active {
    transform: scale(0.95);
  }
  .tools.block {
    justify-content: space-between;
    gap: 0;
  }
  .tool {
    display: grid;
    justify-items: center;
    flex: 1;
    max-width: 6rem;
    padding-bottom: var(--s4);
    border-radius: var(--round);
    color: var(--ink-1);
  }
  .face {
    display: grid;
    place-items: center;
    height: 2.5rem;
  }
  .tool .t-small {
    color: var(--ink-2);
  }
  .tool:disabled {
    opacity: 0.4;
  }
  /* Words that do not fit beside one another, at large text, take a second row. */
  .tools.block {
    flex-wrap: wrap;
  }
  /* Large text on a narrow phone: five buttons give up width together, down to what a finger needs. */
  @media (max-width: 19rem) {
    .transport.block :global(.ib) {
      width: min(calc(var(--control) + 0.75rem), 15vw);
      height: min(calc(var(--control) + 0.75rem), 15vw);
    }
    .main {
      width: min(4.5rem, 20vw);
      height: min(4.5rem, 20vw);
    }
    .transport.block :global(svg) {
      max-width: 100%;
    }
  }
</style>
