<script lang="ts">
  import { untrack } from 'svelte';
  import { data, house, notices, session, type Screen } from '../lib/api';
  import { calledOf } from '../lib/format/words';
  import { player } from '../lib/player';
  import { Button, EmptyState, Icon, Sheet, Skeleton, type IconName } from '../lib/ui';
  import { stage } from './stage.svelte';
  import { later } from '../lib/api/later';
  import { read, standsWhile } from '../lib/holds.svelte';

  /*
   * Moving what plays between devices: there and on from here, or theirs to this one. The device that gives it up stops first, so the
   * other one finds the connection free and the place saved.
   */
  const open = $derived(stage.panel === 'screens');
  const close = () => stage.panel === 'screens' && (stage.panel = '');
  const others = $derived(house.screens.filter((s) => !s.this));
  const ready = $derived(others.filter((s) => s.online));
  const away = $derived(others.filter((s) => !s.online).map((s) => s.name));
  let busy = $state('');
  // Read again when the sheet opens; from then on the server says when a device plays something else (frame/HouseSheet.svelte).
  $effect(() => {
    if (open) untrack(() => data.screens().expire());
  });
  const KIND: Record<string, IconName> = { tv: 'tv', phone: 'phone', tablet: 'tablet', desktop: 'desktop' };

  async function send(s: Screen) {
    const target = player.here();
    const card = player.card;
    if (!target || !card) return;
    busy = s.id;
    try {
      player.pause();
      await later.command(s.id, { do: 'play', target });
      close();
      await player.stop();
      const note = notices.say(`Playing ${calledOf(card, session.prefs.clock24)} on ${s.name}.`, {
        kind: 'good',
        stay: 12_000,
        action: { label: 'Bring it back', run: () => void fetchBack(s, card.key) },
      });
      standsWhile(note, stillThere(s, card.key));
    } catch (err) {
      player.resume();
      notices.fail(err);
    } finally {
      busy = '';
    }
  }
  /**
   * The other device still has what was sent, or is about to: "Bring it back" stops it, and must not stop what somebody
   * else has started there since.
   */
  function stillThere(s: Screen, key: string): () => boolean | undefined {
    const had = s.playing?.key;
    let came = false;
    return () =>
      read(data.screens(), (all) => {
        const there = all.find((x) => x.id === s.id)?.playing;
        if (there && (there.key === key || there.play?.key === key)) return (came = true);
        return came || (there && there.key !== had) ? false : undefined;
      });
  }
  async function fetchBack(s: Pick<Screen, 'id' | 'playing'>, key: string) {
    try {
      await later.command(s.id, { do: 'stop' });
    } catch (err) {
      notices.fail(err);
      return;
    }
    // Its last word is on the way: a moment, and the place is the newest one.
    setTimeout(() => void player.play({ key }, { ...(s.playing ? { card: s.playing } : {}) }), 500);
  }
  function bring(s: Screen) {
    if (!s.playing) return;
    close();
    void fetchBack(s, s.playing.play?.key ?? s.playing.key);
  }
  const control = (s: Screen, what: 'toggle' | 'stop') =>
    void later.command(s.id, { do: what }).catch((err: unknown) => notices.fail(err));
</script>

<Sheet bind:open={() => open, (v) => !v && close()} title="Other devices" over>
  {#if !data.screens().data && data.screens().error}
    <EmptyState small title="Couldn't load the devices" say={data.screens().error?.message}>
      <Button onclick={() => void data.screens().refresh()}>Try again</Button>
    </EmptyState>
  {:else if !data.screens().data}
    <Skeleton w="60%" /><Skeleton w="40%" />
  {:else if ready.length === 0}
    <EmptyState
      small
      title="No other devices are on"
      say="Open Tallylamp on a TV, phone or computer to see it here."
      icon="tv"
    />
  {:else}
    <ul data-nav="list">
      {#each ready as s (s.id)}
        <li>
          <Icon name={KIND[s.kind] ?? 'desktop'} size={1.5} />
          <div class="words">
            <p class="t-label cut">{s.name}</p>
            <p class="t-small ink-2 cut">
              {s.playing ? (s.playing.on?.title ?? calledOf(s.playing, session.prefs.clock24)) : 'Nothing playing'}
            </p>
          </div>
          <div class="do" data-nav="row">
            {#if s.playing}
              <Button size="s" onclick={() => bring(s)}>Play here</Button>
              <Button size="s" kind="quiet" onclick={() => control(s, 'toggle')}>Pause</Button>
            {/if}
            {#if player.session}<Button
                size="s"
                kind={s.playing ? 'quiet' : 'primary'}
                busy={busy === s.id}
                onclick={() => void send(s)}
              >
                Play there
              </Button>{/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {#if away.length}<p class="t-small ink-2">Offline: {away.join(', ')}.</p>{/if}
  {#if player.other.kind}
    <div class="cast">
      <Button icon={player.other.kind === 'airplay' ? 'airplay' : 'cast'} wide onclick={() => void player.pickOther()}>
        {player.other.kind === 'airplay' ? 'AirPlay to a TV or speaker' : 'Cast to a TV'}
      </Button>
    </div>
  {/if}
</Sheet>

<style>
  ul {
    display: grid;
    gap: var(--s16);
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s8) var(--s12);
  }
  li > :global(svg) {
    color: var(--ink-2);
  }
  .do {
    grid-column: 2;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s4);
  }
  p.ink-2:last-child,
  ul + p {
    margin-top: var(--s16);
  }
  .cast {
    margin-top: var(--s16);
  }
</style>
