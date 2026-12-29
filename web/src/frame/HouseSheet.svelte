<script lang="ts">
  import { untrack } from 'svelte';
  import { data, house, notices, session, type Line, type Screen } from '../lib/api';
  import { stopLine } from '../lib/api/acts';
  import { joinLine, play, watchHref } from '../lib/actions';
  import { router } from '../router';
  import { clock } from '../lib/clock.svelte';
  import { atClock } from '../lib/format/before';
  import { ago, around, clockTime, left, midway, span } from '../lib/format/time';
  import { calledOf } from '../lib/format/words';
  import { player } from '../lib/player';
  import {
    Button,
    Icon,
    IconButton,
    Lamp,
    menu,
    Plate,
    Poster,
    Progress,
    Sheet,
    Skeleton,
    type IconName,
  } from '../lib/ui';
  import NameDevice from './NameDevice.svelte';
  import Unread from '../lib/ui/Unread.svelte';
  import Taken from './Taken.svelte';
  import { lampOf } from './words';
  import { later } from '../lib/api/later';

  interface Props {
    open: boolean;
  }
  let { open = $bindable() }: Props = $props();

  const line = $derived(house.line);
  const now = $derived(clock.minute);
  const card = $derived(line.state === 'busy' ? line.card : undefined);
  const rec = $derived(line.recording);
  /** What is being saved from earlier is not what that channel has on now, and a recording goes by its booking. */
  const on = $derived(line.use === 'fetch' || rec ? undefined : card?.on);
  const live = $derived(card?.kind === 'channel' || card?.kind === 'event');
  const others = $derived(house.screens.filter((s) => !s.this));
  const adult = $derived(session.profile?.kind !== 'kid');
  /** This device's own video while its page is not up: a way back and a way to stop, whatever has the connection. */
  const mine = $derived(player.on && !player.atPlayer ? player.card : undefined);
  /** The connection is on it: then it is said above, once. */
  const above = $derived(!!mine && !!line.mine && card?.key === mine.key);
  const back = () => ((open = false), player.target && router.go(watchHref(player.target.key)));
  const stop = () => ((open = false), void player.stop());
  /** Who watches, where the sentence about the connection has not said it. */
  const who = $derived(line.watching && !line.say.includes(line.watching) ? line.watching : '');
  /** What the question was asked about: its words stay, and somebody else by then is not stopped. */
  let sure = $state.raw<Line>();
  $effect(() => {
    if (!open) return void (sure = undefined);
    // Who has the line can stay while somebody joins, or a recording starts on it: the press would take those too. And
    // the words can stay while the holder is another one, as after that device changed channels.
    if (!sure || (line.holder === sure.holder && line.stops === sure.stops)) return;
    sure = undefined;
    untrack(() => notices.say('What would be stopped has changed.'));
  });
  // The list of screens is read again when the sheet opens. While it is open the server says when it is another one
  // (`changed` with `screens`: a screen joined what was on, left it or plays something else).
  $effect(() => {
    if (!open) return;
    untrack(() => data.screens().expire());
  });

  const KIND: Record<string, IconName> = { tv: 'tv', phone: 'phone', tablet: 'tablet', desktop: 'desktop' };
  function control(s: Screen, at: Element) {
    const send = (c: Parameters<typeof later.command>[1]) => () =>
      void later.command(s.id, c).catch((e: unknown) => notices.fail(e));
    const had = s.playing?.key;
    const moved = () =>
      house.screens.find((x) => x.id === s.id)?.playing?.key === had
        ? undefined
        : `What plays on ${s.name} has changed.`;
    menu.open(
      [
        s.playing && { label: 'Play or pause', icon: 'pause', moved, run: send({ do: 'toggle' }) },
        s.playing && { label: 'Stop', icon: 'stop', moved, run: send({ do: 'stop' }) },
        player.target && {
          label: `Play ${player.card ? calledOf(player.card, session.prefs.clock24) : 'this'} there`,
          icon: 'cast',
          run: send({ do: 'play', target: player.target }),
        },
      ],
      { at, title: s.name },
    );
  }
  function here(s: Screen) {
    if (!s.playing) return;
    open = false;
    play(s.playing.play ?? { key: s.playing.key }, s.playing);
  }
</script>

<Sheet bind:open title="Activity">
  <div class="stack">
    <section class="line" data-hue={card?.hue}>
      {#if card}
        <span class={['art', { tall: !live }]}>
          {#if live}<Plate
              name={card.title}
              logo={card.logo}
              plate={card.plate}
              hue={card.hue}
              width={5.5}
            />{:else}<Poster {card} width={64} />{/if}
        </span>
        <div class="what">
          <p class="t-head cut-2">{rec?.card.title ?? on?.title ?? card.title}</p>
          {#if card.kind === 'episode' && card.sub}<p class="t-body ink-2 cut num">{card.sub}</p>{/if}
          <p class="t-label ink-2 state">
            <!-- When a recording ends is read whole, however large the text. -->
            <Lamp state={lampOf(line, house.prompts)} /><span class={{ 'cut-2': !rec }}>
              {rec
                ? `Recording${rec.part ? ' a part' : ''} until ${clockTime(rec.until!, session.prefs.clock24)}`
                : line.say}
            </span>
          </p>
          {#if line.since || on}
            <p class="t-small ink-2 num">
              {[
                rec?.part ? `Part of ${rec.part}` : '',
                who,
                line.since ? `${who || rec?.part ? 'on' : 'On'} for ${span(now - line.since)}` : '',
                on ? left(on.stop - now) : '',
              ]
                .filter(Boolean)
                .slice(0, 2)
                .join(', ')}
            </p>
          {/if}
        </div>
      {:else}
        <div class="what">
          <p class="t-label state">
            <Lamp state={lampOf(line, house.prompts)} />{line.say ||
              (line.state === 'free' ? 'Nothing is streaming.' : 'Stream status unavailable.')}
          </p>
        </div>
      {/if}
      {#if card && (above || line.join || (line.canStop && adult))}
        <div class="do">
          {#if line.join && !line.mine}<Button kind="primary" icon="play" onclick={() => ((open = false), joinLine())}>
              {live ? 'Join stream' : 'Watch on this device'}
            </Button>{/if}
          {#if above}<Button kind="primary" icon="expand" onclick={back}>Return to player</Button>{/if}
          {#if above && !(line.canStop && adult)}<Button icon="stop" onclick={stop}>Stop</Button>{/if}
          {#if line.canStop && adult}
            {#if sure}
              <Button icon="stop" note={sure.stops} onclick={() => (void stopLine(sure!.holder), (sure = undefined))}>
                Stop stream
              </Button>
              <Button kind="quiet" onclick={() => (sure = undefined)}>Cancel</Button>
            {:else}<Button icon="stop" onclick={() => (sure = line)}>Stop stream</Button>{/if}
          {/if}
        </div>
      {/if}
    </section>

    {#if mine && !above}
      <section class="row own">
        <Icon name="play" size={1.375} />
        <div class="what">
          <p class="t-label cut-2">{calledOf(mine, session.prefs.clock24)}</p>
          <p class="t-small ink-2">On this device</p>
        </div>
        <div class="do">
          <Button size="s" kind="primary" icon="expand" onclick={back}>Return to player</Button>
          <Button size="s" icon="stop" onclick={stop}>Stop</Button>
        </div>
      </section>
    {/if}

    {#if line.taken}<Taken taken={line.taken} />{/if}
    {#if line.unnamed}<NameDevice device={line.unnamed} />{/if}

    {#if line.fetch && line.fetch.card.key !== card?.key}
      <section class="row">
        <Icon name="fetch" size={1.375} />
        <div class="what">
          <p class="t-label cut">Saving {line.fetch.card.title} to server</p>
          <Progress value={line.fetch.part} label="Saving progress" />
          <p class="t-small ink-2 num">
            {Math.round(line.fetch.part * 100)}%{line.fetch.eta && line.fetch.eta > now
              ? `, about ${span(line.fetch.eta - now)} more`
              : ''}
          </p>
        </div>
      </section>
    {/if}

    {#if adult && session.features?.tvWaits}
      <p class="t-small ink-2">
        Other TV apps wait while Tallylamp is streaming.
        <a href={router.href('settings', { section: 'connection' })}>See connection settings</a>
      </p>
    {/if}

    {#if line.next}
      {const on = $derived(line.next.channelName ?? line.next.card.sub)}
      <section class="row">
        <Icon name="record" size={1.375} />
        <div class="what">
          <p class="t-label cut">{line.next.card.title}</p>
          <p class="t-small ink-2 num">
            <!-- One that is called after its channel has said where. -->
            Recording {atClock(around(line.next.start, now, session.prefs.clock24))}{line.next.card.title === on
              ? ''
              : ` on ${on}`}{line.next.clash ? `. ${line.next.clash}` : ''}
          </p>
        </div>
      </section>
    {/if}

    {#if !data.screens().data}
      <section>
        <h3 class="t-label ink-2">Other devices</h3>
        {#if data.screens().error}
          <Unread
            title="Couldn't load the devices"
            why={data.screens().error!.message}
            busy={data.screens().busy}
            again={() => data.screens().refresh()}
          />
        {:else}<Skeleton w="60%" />{/if}
      </section>
    {:else if others.length}
      <section>
        <h3 class="t-label ink-2">Other devices</h3>
        <ul>
          {#each others as s (s.id)}
            <li class="row">
              <span class={{ off: !s.online }}><Icon name={KIND[s.kind] ?? 'desktop'} size={1.375} /></span>
              <div class="what">
                <p class="t-label cut">{s.name}</p>
                <p class="t-small ink-2 cut num">
                  {s.playing
                    ? s.playing.on?.title
                      ? `${s.playing.title}, ${s.playing.on.title}`
                      : calledOf(s.playing, session.prefs.clock24)
                    : s.online
                      ? 'Nothing playing'
                      : s.lastSeen
                        ? `Last seen ${midway(ago(s.lastSeen, now))}`
                        : 'Offline'}
                </p>
              </div>
              {#if s.playing}<Button size="s" onclick={() => here(s)}>Play here</Button>{/if}
              {#if s.online && (s.playing || player.target)}<IconButton
                  icon="more"
                  label="Control {s.name}"
                  size="s"
                  onclick={(e) => control(s, e.currentTarget)}
                />{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if adult}
      <Button
        kind="quiet"
        icon="clock"
        onclick={() => ((open = false), router.go(router.href('settings', { section: 'log' })))}
      >
        View activity log
      </Button>
    {/if}
  </div>
</Sheet>

<style>
  .stack {
    display: grid;
    gap: var(--s24);
  }
  .line {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--s16);
    align-items: center;
  }
  .art {
    width: 5.5rem;
  }
  .art.tall {
    width: 4rem;
  }
  .what {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.25rem;
  }
  .state {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
  }
  .state > :global(svg) {
    transform: translateY(0.0625rem);
  }
  /* On two lines, a time is not left with its "PM" alone on the second. */
  .state > span {
    text-wrap: balance;
  }
  .do {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3.25rem;
  }
  .own {
    flex-wrap: wrap;
  }
  .own > .what {
    flex-basis: 8rem;
  }
  .row > :global(svg),
  .row > span {
    color: var(--ink-2);
  }
  .off {
    opacity: 0.5;
  }
  h3 {
    margin-bottom: var(--s4);
  }
  /* Large text on a narrow phone: the picture gives the words its room, and names take the lines they need. */
  @media (max-width: 19rem) {
    .line {
      grid-template-columns: minmax(0, 1fr);
    }
    .art {
      display: none;
    }
    .row {
      flex-wrap: wrap;
    }
    .row > .what {
      flex-basis: 60%;
    }
    .what > .cut {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  }
</style>
