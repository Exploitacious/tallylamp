<script lang="ts">
  import { data } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { left } from '../lib/format/time';
  import { actsOf, flagOf, phaseOf, programs, watch, whenOf } from '../lib/guide/programs.svelte';
  import { session } from '../lib/api';
  import { player } from '../lib/player';
  import { recordingWords } from '../lib/record';
  import RecordMark from '../lib/RecordMark.svelte';
  import { Button, IconButton, menu, Skeleton, type MenuItems } from '../lib/ui';
  import PictureTools from '../frame/PictureTools.svelte';
  import type { Pointed } from './Grid.svelte';

  interface Props {
    p: Pointed | undefined;
    items: (p: Pointed) => MenuItems;
    onopen: (p: Pointed) => void;
    /** Room for the picture beside it. */
    picture?: boolean;
    /** A narrow screen: what it is above, what can be done below. */
    tight?: boolean;
    /** How tall it is drawn, for what stands above the foot of the page. */
    tall?: number;
  }
  let { p, items, onopen, picture = false, tight = false, tall = $bindable(0) }: Props = $props();

  const now = $derived(clock.minute);
  const program = $derived(p?.cell?.p);

  // The description is asked for when people stop moving, not for every box they pass.
  let settled = $state.raw<Pointed>();
  $effect(() => {
    const next = p;
    const wait = setTimeout(() => (settled = next), 130);
    return () => clearTimeout(wait);
  });
  const detail = $derived(settled?.cell?.p ? data.program(settled.channel.key, settled.cell.p.s) : undefined);
  const about = $derived(
    detail?.data && detail.data.program.s === program?.s && detail.data.channel.key === p?.channel.key
      ? detail.data
      : undefined,
  );
  const acts = $derived(p && program ? actsOf(p.channel, program, now, about?.actions) : []);
  const shown = $derived(acts.filter((a) => a.id !== 'record-series').slice(0, 3));
  const planned = $derived(p && program ? programs().recordState(p.channel.key, program) : undefined);
  const parts = $derived(p && program ? programs().partsSaid(p.channel.key, program) : []);
  /** A button here has no room for the hours of what it cancels: they are said beside it. */
  const booked = $derived(
    parts.length ? parts.join(' ') : p && program ? programs().otherSaid(p.channel.key, program) : undefined,
  );
  const facts = $derived.by(() => {
    if (!p) return '';
    if (!program) return p.cell && !p.cell.bare && !p.head ? whenOf(p.cell, now, session.prefs.clock24) : '';
    // What is planned leads the line: in the markup the space after its comma was trimmed away.
    const words = planned ? [recordingWords(planned)] : [];
    words.push(p.channel.name, whenOf(program, now, session.prefs.clock24));
    if (phaseOf(program, now) === 'on') words.push(left(program.e - now));
    return words.join(', ');
  });
</script>

<section class={['reader', { picture, tight }]} aria-label="About the program" bind:offsetHeight={tall}>
  {#if p}
    <div class="what">
      <p class={['t-head', tight ? 'cut-2' : 'cut']}>
        {#if program}{program.t}{#if program.sub || program.n}<span class="sub t-label ink-2">
              {[program.n, program.sub].filter(Boolean).join(', ')}
            </span>{/if}{:else}{p.channel.name}{/if}
      </p>
      <p class={['t-small ink-2 num', tight ? 'cut-2' : 'cut']}>
        {#if planned}<RecordMark state={planned} said />{/if}
        {facts}{#if program && flagOf(program)}, <span class="flag">{flagOf(program)}</span>{/if}
      </p>
    </div>
    <!-- Where there is no room for the description, what is booked of the program is still said. -->
    <p class="desc t-small ink-2">
      {#if program && booked}<span class="part">{booked}</span>{/if}<span class="more">
        {#if about}{about.desc ?? ''}
        {:else if program && detail?.error}
          Couldn't load the description. {detail.error.message}
          <button type="button" class="again" onclick={() => void detail.refresh()}>Try again</button>
        {:else if program}<Skeleton w="12rem" />
        {:else if p.cell?.bare}No program information. You can still watch this channel.
        {:else}No program information for this time.{/if}
      </span>
    </p>
    <div class="do">
      {#if program}
        {#each shown as a (a.id)}
          <Button
            size="s"
            class={a.id.startsWith('record:') || (a.id === 'record' && a.on) ? 'named' : ''}
            kind={a.first && a.id !== 'record' ? 'primary' : 'plain'}
            icon={a.icon}
            pressed={a.on}
            title={a.note ? `${a.label}, ${a.note}` : undefined}
            onclick={a.run}
          >
            {a.label}
          </Button>
        {/each}
      {:else}
        <Button size="s" kind="primary" icon="play" onclick={() => watch(p.channel)}>Watch</Button>
      {/if}
      <!-- The two small ones go to a next row together. -->
      <span class="ends">
        {#if program}<IconButton icon="info" label="Program details" hint="i" size="s" onclick={() => onopen(p)} />{/if}
        <IconButton
          icon="more"
          label="More"
          hint="."
          size="s"
          onclick={(e) => menu.open(items(p), { at: e.currentTarget, title: program?.t ?? p.channel.name })}
        />
      </span>
    </div>
  {/if}
  {#if picture}<div class="set" data-mini {@attach player.asDock}>
      {#if !player.failure}<PictureTools />{/if}
    </div>{/if}
</section>

<style>
  .reader {
    display: grid;
    grid-template-columns: minmax(15rem, 0.9fr) minmax(8rem, 1fr) 24rem;
    align-items: center;
    gap: var(--s24);
    height: 5rem; /* two rows of buttons */
    padding: 0 calc(var(--gutter) - var(--s8)) 0 var(--gutter);
    background: var(--glass-1);
    border-top: 1px solid var(--line-1);
  }
  .what {
    display: grid;
    gap: 0.125rem;
    min-width: 0;
  }
  .sub {
    margin-left: 0.625rem;
  }
  .flag,
  .part {
    color: var(--ink-1);
  }
  .again {
    text-decoration: underline;
  }
  .part {
    margin-right: 0.3em;
  }
  .desc {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    max-width: 34rem;
    overflow: hidden;
  }
  /* As wide as it gets, so that the words beside it stay where they are. */
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 0.25rem 0.375rem;
  }
  .ends {
    display: flex;
    gap: inherit;
  }
  /*
   * A button that names a booking goes by whatever somebody called it: a long name ends in dots here, and is whole in the
   * sentence beside it. Every other button keeps its words, and takes a second row where they do not fit beside each other.
   */
  .do :global(.named) {
    max-width: 16rem;
  }
  .do :global(.named .says) {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* A picture does not grow with the text: its column is counted in px. */
  .picture {
    grid-template-columns: minmax(14rem, 0.9fr) minmax(8rem, 1fr) 24rem 235px;
    height: 9.25rem;
    padding-right: var(--s8);
  }
  .picture .desc {
    -webkit-line-clamp: 6;
    line-clamp: 6;
  }
  :global(:root) {
    --reader: 6.75rem;
  }
  /* Words and buttons decide how tall it is here: large text or a booking's sentence takes what it needs. */
  .tight {
    grid-template-columns: minmax(14rem, 1fr) minmax(0, auto);
    align-content: center;
    gap: var(--s4) var(--s16);
    height: auto;
    min-height: var(--reader);
    padding-block: var(--s4);
  }
  .tight .do :global(.named) {
    max-width: 12rem;
  }
  .tight .desc {
    grid-row: 2;
    grid-column: 1 / -1;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    min-height: 2rem;
    max-width: none;
  }
  /* The sentence about a booking is read to its end, before the description gets a line. */
  .desc:has(.part) {
    -webkit-line-clamp: 4;
    line-clamp: 4;
  }
  .set {
    position: relative;
    align-self: center;
    aspect-ratio: 16 / 9;
  }
  /* A short screen, in the text's size: the description gives its lines to the grid. */
  @media (max-height: 24rem) {
    :global(:root) {
      --reader: 4.5rem;
    }
    .tight {
      padding-block: 2px; /* every px here is one off the grid's second row */
    }
    .tight .more {
      display: none;
    }
    .tight .desc {
      display: block;
      min-height: 0;
    }
    .tight .desc:not(:has(.part)) {
      display: none;
    }
  }
  /* Where the buttons beside them would leave the words a few letters, the buttons stand under them. */
  @media (max-width: 46rem) {
    .tight {
      grid-template-columns: minmax(0, 1fr);
    }
    .tight .do {
      justify-content: flex-start;
    }
    .tight .do :global(.named) {
      max-width: 16rem;
    }
  }
  @media (max-width: 39rem) {
    :global(:root) {
      --reader: 8rem;
    }
    .tight .more {
      display: none;
    }
    .tight .desc {
      display: block;
      min-height: 0;
    }
    .tight .desc:not(:has(.part)) {
      display: none;
    }
  }
</style>
