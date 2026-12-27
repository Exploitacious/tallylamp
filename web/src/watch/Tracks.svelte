<script lang="ts">
  import { notices, session } from '../lib/api';
  import { setPrefs } from '../lib/api/acts';
  import { langName } from '../lib/format/langs';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { readHouse } from '../lib/player/house';
  import SubtitleSheet from '../subtitles/SubtitleSheet.svelte';
  import { decode, LARGEST, parse } from '../lib/player/subfile';
  import { Button, Chips, Icon, IconButton, Sheet, Switch } from '../lib/ui';
  import { stage } from './stage.svelte';
  import { oneSound } from './words';

  // Subtitles and voices. What is chosen here is remembered for the show; how it looks belongs to the person.
  let open = $derived(stage.panel === 'tracks');
  const SIZES = ['75', '100', '130', '170', '220'];
  const size = $derived(
    SIZES.reduce((a, b) =>
      Math.abs(+b - session.prefs.subtitleSize) < Math.abs(+a - session.prefs.subtitleSize) ? b : a,
    ),
  );
  const NAMES: Record<string, string> = {
    '75': 'Small',
    '100': 'Normal',
    '130': 'Large',
    '170': 'Larger',
    '220': 'Huge',
  };
  const BACKS = [
    { value: 'box', label: 'Shaded' },
    { value: 'solid', label: 'Black' },
    { value: 'none', label: 'None' },
  ];
  const later = $derived(player.textDelay);
  const show = $derived(player.card?.kind === 'episode');
  const pictures = $derived((player.session?.text ?? []).filter((t) => t.kind === 'image').length);
  const drawn = $derived(
    (player.session?.text ?? []).filter((t) => t.kind === 'image' && t.lang).map((t) => langName(t.lang!)),
  );
  /** A file from this screen: for a film that came without words, or with pictures of them. */
  let picker = $state<HTMLInputElement>();
  async function opened() {
    const file = picker?.files?.[0];
    if (picker) picker.value = ''; // the same one can be chosen again
    if (!file) return;
    const spoken = file.size > LARGEST ? [] : parse(decode(await file.arrayBuffer()));
    if (!spoken.length) return void notices.say(`${file.name} has no subtitles in it.`, { kind: 'warn' });
    player.openText(
      file.name.replace(/\.(?:srt|vtt)$/i, ''),
      spoken.map((s) => new VTTCue(s.from, s.to, s.text)),
    );
  }
  /** A film or an episode can have subtitles of the house's own, which a grown-up adds. */
  const titled = $derived(player.session?.kind === 'film' || player.session?.kind === 'episode');
  let house = $state(false);
  const added = (id: number) => void readHouse(player, id).catch((err) => console.warn('subtitles', err));
  const texts = $derived([{ id: -1, label: 'Off', lang: '' }, ...player.text]);
</script>

{#snippet choice(label: string, on: boolean, run: () => void, first: boolean)}
  <button
    type="button"
    class="pick t-label"
    role="radio"
    aria-checked={on}
    data-autofocus={first ? '' : undefined}
    onclick={run}
  >
    <span class="tick">
      {#if on}<Icon name="check" size={1.125} />{/if}
    </span>
    <span class="cut">{label}</span>
  </button>
{/snippet}

<Sheet
  bind:open={() => open, (v) => !v && stage.panel === 'tracks' && (stage.panel = '')}
  title="Subtitles and audio"
  over
>
  <div class="stack">
    <section>
      <h3 class="t-label">Subtitles</h3>
      <div role="radiogroup" aria-label="Subtitles" data-nav="list">
        {#each texts as t (t.id)}
          {@render choice(t.label, player.textNow === t.id, () => player.setText(t.id), player.textNow === t.id)}
        {/each}
      </div>
      {#if texts.length > 1 && pictures}<p class="t-small ink-2">
          {drawn.length ? [...new Set(drawn)].join(', ') : 'More'}: {player.isLive ? 'sent' : 'stored'} as pictures, which
          a browser can't show.
        </p>{/if}
      {#if texts.length === 1}
        <p class="t-small ink-2">
          {player.isLive
            ? pictures
              ? `This channel sends its subtitles${drawn.length ? ` (${[...new Set(drawn)].join(', ')})` : ''} as pictures, which a browser can't show.`
              : 'This channel has not sent any captions yet. They show up here when it does.'
            : pictures
              ? 'This copy has subtitles stored as pictures, which cannot be shown. Another copy may have better ones.'
              : 'This copy has none. Another copy may.'}
        </p>
      {/if}
      {#if titled && !session.kid}
        <Button kind="quiet" size="s" icon="plus" onclick={() => (house = true)}>Add or find subtitles</Button>
      {:else if !player.isLive && !look.tv}
        <Button kind="quiet" size="s" icon="plus" onclick={() => picker?.click()}>Open a subtitle file</Button>
        <input bind:this={picker} type="file" accept=".srt,.vtt" hidden onchange={() => void opened()} />
      {/if}
    </section>

    {#if player.textNow >= 0}
      <section class="looks">
        <div>
          <h3 class="t-label">Size</h3>
          <Chips
            label="Size of subtitles"
            wrap
            chips={SIZES.map((s) => ({ value: s, label: NAMES[s]! }))}
            value={size}
            onchange={(s) => setPrefs({ subtitleSize: Number(s) })}
          />
        </div>
        <div>
          <h3 class="t-label">Behind the words</h3>
          <Chips
            label="Behind the words"
            wrap
            chips={BACKS}
            value={session.prefs.subtitleBack || 'box'}
            onchange={(b) => setPrefs({ subtitleBack: b })}
          />
        </div>
        <div class="delay" data-nav="row">
          <h3 class="t-label">Timing</h3>
          <IconButton
            icon="left"
            label="Subtitles sooner"
            kind="plain"
            size="s"
            onclick={() => player.setDelay(later - 0.2)}
          />
          <span class="t-label num" role="status">
            {later === 0 ? 'As they come' : `${Math.abs(later).toFixed(1)} s ${later > 0 ? 'later' : 'sooner'}`}
          </span>
          <IconButton
            icon="right"
            label="Subtitles later"
            kind="plain"
            size="s"
            onclick={() => player.setDelay(later + 0.2)}
          />
        </div>
      </section>
    {/if}

    <section>
      <h3 class="t-label">Audio</h3>
      {#if player.audio.length > 1}
        <div role="radiogroup" aria-label="Audio" data-nav="list">
          {#each player.audio as t (t.id)}
            {@render choice(t.label, player.audioNow === t.id, () => player.setAudio(t.id), false)}
          {/each}
        </div>
      {:else}
        <p class="t-small ink-2">
          {oneSound(player.session)}
        </p>
      {/if}
      {#if player.nightPossible}
        <Switch
          checked={player.nightSound}
          label="Night sound"
          note="Brings quiet voices up and loud noises down"
          onchange={(on) => void player.setNight(on)}
        />
      {/if}
    </section>
    {#if show && (player.textNow >= 0 || player.audio.length > 1)}
      <p class="t-small ink-2">Kept for every episode of {player.card?.title}.</p>
    {/if}
  </div>
</Sheet>

{#if titled && player.session}
  <SubtitleSheet
    bind:open={house}
    key={player.session.key}
    title={player.card?.title ?? 'this'}
    source={player.session.source}
    over
    onadded={(s) => added(s.id)}
  />
{/if}

<style>
  .stack {
    display: grid;
    gap: var(--s24);
  }
  section {
    display: grid;
    gap: var(--s4);
  }
  h3 {
    color: var(--ink-2);
    margin-bottom: var(--s4);
  }
  .pick {
    display: flex;
    align-items: center;
    gap: var(--s8);
    width: calc(100% + 2 * var(--s8));
    min-height: var(--control);
    margin-inline: calc(-1 * var(--s8));
    padding: 0 var(--s8);
    border-radius: var(--round);
  }
  .pick:hover {
    background: var(--glass-2);
  }
  .tick {
    flex: none;
    width: 1.25rem;
  }
  .looks {
    gap: var(--s16);
  }
  .delay {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  .delay h3 {
    flex: 1;
    margin: 0;
  }
  .delay span {
    min-width: 7rem;
    text-align: center;
  }
</style>
