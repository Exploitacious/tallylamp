<script lang="ts">
  import { session, type Recording, type Series } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { clockRange, dayName } from '../../lib/format/time';
  import { recordingWords, stateOfRecording } from '../../lib/record';
  import { contextMenu, Icon, IconButton, menu } from '../../lib/ui';
  import { channelOf, nameOf, recordingMenu, remove } from './recordings';

  /** What is going to be recorded: when, what, and what stands in its way. */
  interface Props {
    list: Recording[];
    ruleOf?: (r: Recording) => Series | undefined;
    /** On the page of a series its name says nothing new: the episode leads. */
    own?: boolean;
  }
  let { list, ruleOf = () => undefined, own = false }: Props = $props();
  const now = $derived(clock.minute);
  const h24 = $derived(session.prefs.clock24);
  const items = (r: Recording) => recordingMenu(r, ruleOf(r));
  const episode = (r: Recording) => (r.card.sub !== channelOf(r) ? r.card.sub : '');
  const name = (r: Recording) => (own && episode(r)) || r.card.title;
  const about = (r: Recording) =>
    [
      [own || name(r) === channelOf(r) ? '' : channelOf(r), own ? '' : episode(r), r.code].filter(Boolean).join(', '),
      own ? r.about : '',
    ]
      .filter(Boolean)
      .join('. ');
</script>

<ul class="rows" data-nav="list">
  {#each list as r (r.id)}
    <li
      {@attach contextMenu(
        () => items(r),
        () => nameOf(r),
      )}
    >
      <button
        type="button"
        class="line"
        data-fk={r.card.key}
        onclick={(e) => menu.open(items(r), { at: e.currentTarget, title: nameOf(r) })}
      >
        <span class="time t-label num">
          {dayName(r.start, now)}
          <span class="t-small ink-2">{clockRange(r.start, r.stop, h24)}</span>
        </span>
        <span class="what">
          <span class="t-label cut-2">{name(r)}</span>
          <span class="t-small ink-2 cut-2">{about(r)}</span>
          {#if r.note}<span class="t-small ink-2">{r.note}</span>{/if}
          {#if r.clash}<span class="clash t-small">
              <Icon name="warn" size={0.9375} /><span>
                {stateOfRecording(r) === 'conflict' ? `${recordingWords('conflict')}. ` : ''}{r.clash}. {r.plan}
              </span>
            </span>
          {:else if r.later}<span class="t-small ink-2">{r.plan}</span>{/if}
        </span>
        {#if r.series && !own}
          {const set = $derived(ruleOf(r)?.rule?.minutes ? 'Part of a weekly schedule' : 'Part of a series')}
          <span class="ink-2" title={set}><Icon name="loop" size={1.125} /><span class="vh">{set}</span></span>
        {/if}
        {#if r.must}<span class="ink-2" title="Records even if someone is watching">
            <Icon name="lock" size={1.125} /><span class="vh">Records even if someone is watching</span>
          </span>{/if}
      </button>
      {#if !session.kid}<IconButton
          icon="close"
          label="Cancel {nameOf(r)}, {dayName(r.start, now)}"
          size="s"
          tabindex={-1}
          onclick={() => void remove(r)}
        />{/if}
    </li>
  {/each}
</ul>

<style>
  .rows {
    margin-inline: calc(-1 * var(--s8));
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s8);
    padding-right: var(--s8);
    border-radius: var(--round);
  }
  .line {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--s16);
    min-width: 0;
    min-height: 4rem;
    padding: 0.5rem var(--s8);
    border-radius: var(--round);
    text-align: left;
    outline-offset: calc(-1 * var(--focus)) !important;
  }
  .time {
    display: grid;
    flex: none;
    width: 9.5rem;
  }
  .what {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .clash {
    display: flex;
    gap: 0.375rem;
  }
  .clash > :global(svg) {
    flex: none;
    margin-top: 0.0625rem;
    color: var(--warn);
  }
  @media (hover: hover) {
    li:hover {
      background: var(--glass-2);
    }
  }
  @media (max-width: 699px) {
    .time {
      width: 6.75rem;
    }
    .line {
      gap: var(--s12);
    }
  }
  /* Large text, on a phone and up to a laptop: the day and the hours take a line, what is recorded has the one under it. */
  @media (max-width: 18rem), (min-width: 700px) and (max-width: 46rem) {
    .line {
      flex-wrap: wrap;
    }
    .time {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      column-gap: var(--s12);
      width: 100%;
    }
    .what {
      flex-basis: 6rem;
    }
  }
  /* On a phone the names are read whole, and the button stops growing. */
  @media (max-width: 18rem) {
    .what > .cut-2 {
      -webkit-line-clamp: none;
      line-clamp: none;
      overflow-wrap: anywhere;
    }
    li > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
</style>
