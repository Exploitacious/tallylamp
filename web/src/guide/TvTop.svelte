<script lang="ts">
  import { data, session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { left, through } from '../lib/format/time';
  import { canReplay, flagOf, phaseOf, programs, whenOf } from '../lib/guide/programs.svelte';
  import { player } from '../lib/player';
  import RecordMark from '../lib/RecordMark.svelte';
  import { Icon, Plate, Progress, Skeleton } from '../lib/ui';
  import type { Pointed } from './Grid.svelte';

  /** The upper half across the room: what the box under the ring is, and the picture that goes on playing. */
  interface Props {
    p: Pointed | undefined;
  }
  let { p }: Props = $props();

  const now = $derived(clock.minute);
  const program = $derived(p?.cell?.p);
  let settled = $state.raw<Pointed>();
  $effect(() => {
    const next = p;
    const wait = setTimeout(() => (settled = next), 180);
    return () => clearTimeout(wait);
  });
  const detail = $derived(settled?.cell?.p ? data.program(settled.channel.key, settled.cell.p.s) : undefined);
  const about = $derived(detail?.data?.program.s === program?.s ? detail?.data : undefined);
  const phase = $derived(program && phaseOf(program, now));
  const planned = $derived(p && program ? programs().recordState(p.channel.key, program) : undefined);
  const parts = $derived(p && program ? programs().partsSaid(p.channel.key, program) : []);
  const told = $derived(!!p && !!program && programs().reminded(p.channel.key, program.s));
  const picture = $derived(player.view !== 'none');
  const does = $derived(
    !p
      ? ''
      : p.head || !program || phase === 'on'
        ? 'Press OK to watch'
        : phase === 'past'
          ? canReplay(p.channel, program, now)
            ? 'Press OK to watch from the beginning'
            : ''
          : 'Press OK to record or set a reminder',
  );
</script>

<div class="top">
  <div class="what">
    {#if p}
      <p class="on t-label ink-2">
        <span class="cut">{p.channel.name}</span>{#if p.channel.number}<span class="num">{p.channel.number}</span>{/if}
      </p>
      <p class="t-title name">{program?.t ?? p.channel.name}</p>
      <p class="t-label facts num">
        {#if planned}<span>
            <RecordMark state={planned} said />
            {programs().recordWords(p.channel.key, program!)}
          </span>{/if}
        {#if told}<Icon name="bellOn" size={1} />{/if}
        {#if program}
          <span>{whenOf(program, now, session.prefs.clock24)}</span>
          {#if phase === 'on'}<span class="ink-2">{left(program.e - now)}</span>{/if}
          {#if flagOf(program)}<span>{flagOf(program)}</span>{/if}
          {#if program.sub}<span class="ink-2 cut">{program.sub}</span>{/if}
        {:else}<span class="ink-2">No program information</span>{/if}
      </p>
      {#if phase === 'on' && program}<div class="bar" data-hue={program.h ?? p.channel.hue}>
          <Progress value={through(program.s, program.e, now)} hue />
        </div>{/if}
      <p class="t-body ink-2 desc">
        {#if parts.length}<span class="part">{parts.join(' ')}</span>{/if}
        {#if about}{about.desc ?? ''}
        {:else if program && detail?.error}
          <!-- Nothing here is pressed with a remote: the program's own sheet, a long press away, asks again. -->
          Couldn't load the description. {detail.error.message}
        {:else if program}<Skeleton w="20rem" />{/if}
      </p>
      <p class="t-small ink-3 hint">
        {[does, 'long press OK for options', 'press left for channel lists']
          .filter(Boolean)
          .join(', ')
          .replace(/^./, (c) => c.toUpperCase())}
      </p>
    {/if}
  </div>
  {#if picture}
    <div class="set" {@attach player.asDock}></div>
  {:else if p}
    <div class="set tube art" data-hue={program?.h ?? p.channel.hue}>
      <Plate name={p.channel.name} logo={p.channel.logo} plate={p.channel.plate} hue={p.channel.hue} width={9} />
    </div>
  {/if}
</div>

<style>
  .top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--s48);
    min-height: 0;
    padding: 0.5rem 0 0.75rem;
  }
  .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
  }
  /* Where a window is too low for all of it, the description gives way: nothing is squeezed into what stands under it. */
  .what > :global(:not(.desc)) {
    flex: none;
  }
  .on {
    display: flex;
    gap: var(--s12);
  }
  .name {
    margin: 0.125rem 0 0.25rem;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 1;
    line-clamp: 1;
    overflow: hidden;
  }
  .facts {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-width: 0;
    white-space: nowrap;
  }
  .bar {
    width: 18rem;
    margin-top: 0.5rem;
  }
  .desc {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    max-width: 38rem;
    margin-top: 0.5rem;
    overflow: hidden;
  }
  .part {
    color: var(--ink-1);
  }
  .hint {
    margin-top: auto;
  }
  /* As tall as the room that Guide.svelte leaves above the rows, but the words keep the larger half where a window is not as wide as a TV. */
  .set {
    width: min(42vw, (100vh - var(--above) - 24.25rem) * 16 / 9);
    aspect-ratio: 16 / 9;
    align-self: start;
  }
  .art {
    display: grid;
    place-items: center;
    background: var(--wash);
  }
</style>
