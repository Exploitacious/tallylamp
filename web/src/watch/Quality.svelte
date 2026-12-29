<script lang="ts">
  import { session as person, type CopyLine } from '../lib/api';
  import { player } from '../lib/player';
  import { Icon, Sheet } from '../lib/ui';
  import { stage } from './stage.svelte';
  import { measured, qualityWords } from './words';

  /*
   * Two different things people call quality: how much of the video is sent to this device, and which of the provider's feeds or versions
   * it comes from. Numbers here were measured while playing; what the provider only claims is in its own name for it.
   */
  let open = $derived(stage.panel === 'quality');
  const s = $derived(player.session);
  const live = $derived(player.isLive);
  const event = $derived(s?.kind === 'event');
  // A movie or an episode is converted only when it is larger, at a higher rate than the server's live sizes. Channels,
  // catch-up and recordings are made at those (internal/live/small.go).
  const film = $derived(s?.kind === 'film' || s?.kind === 'episode');
  const list = $derived(s?.variants ?? []);
  const playing = $derived(s?.source ?? list.find((v) => v.best)?.source);
  const converts = $derived(person.features?.transcode !== false);
  const ways = $derived(
    [
      { id: 'auto', label: 'Automatic', note: "Lowers quality when you're away from home or use Data saver" },
      { id: 'original', label: 'Original', note: s ? qualityWords(s.quality) || 'Unchanged' : '' },
      { id: '720', label: '720p', note: film ? 'Converts larger videos, up to about 4.5 Mbps' : 'Uses about 3 Mbps' },
      { id: '480', label: '480p', note: film ? 'Converts larger videos, up to about 2 Mbps' : 'Uses about 1 Mbps' },
      { id: 'audio', label: 'Audio only', note: 'Listen without video' },
    ].filter((w) => converts || w.id === 'auto' || w.id === 'original'),
  );
  const facts = (v: CopyLine) =>
    [
      v.line || (v.source === playing && s ? measured(s.quality) || v.spec : v.spec),
      // Of the one that plays, only what is odd about it: the line above says what changed.
      v.way && (v.source !== playing || v.odd) ? v.here : '',
      v.inHouse ? 'saved on server' : '',
      v.source === playing ? 'playing now' : v.best && !live ? 'picked for you' : '',
    ]
      .filter(Boolean)
      .join('. ')
      .replace(/\. (saved on server|playing now|picked for you)/g, ', $1');
  const close = () => (stage.panel = '');
</script>

{#snippet pick(label: string, note: string, raw: string, on: boolean, run: () => void)}
  <button type="button" class="pick" role="radio" aria-checked={on} data-autofocus={on ? '' : undefined} onclick={run}>
    <span class="tick">
      {#if on}<Icon name="check" size={1.125} />{/if}
    </span>
    <span class="words">
      <span class="t-label">{label}</span>
      {#if note}<span class="t-small ink-2 num">{note}</span>{/if}
      {#if raw}<span class="t-small ink-3 raw">{raw}</span>{/if}
    </span>
  </button>
{/snippet}

<Sheet
  bind:open={() => open, (v) => !v && stage.panel === 'quality' && close()}
  title={live || event ? 'Quality and feeds' : 'Quality and versions'}
  over
>
  <div class="stack">
    {#if s?.line}
      <p class="t-body num">
        <strong>{s.line}</strong>{s.here ? `. ${s.here}.` : '. Nothing is converted for this device.'}
      </p>
    {/if}
    <section>
      <h3 class="t-label">Streaming quality</h3>
      <div role="radiogroup" aria-label="Quality" data-nav="list">
        {#each ways as w (w.id)}
          {@render pick(w.label, w.note, '', player.quality === w.id, () => {
            close();
            if (w.id !== player.quality) player.useQuality(w.id, `Switching to ${w.label.toLowerCase()}`);
          })}
        {/each}
      </div>
    </section>
    {#if list.length > 1}
      <section>
        <h3 class="t-label">{event ? 'Game feeds' : live ? 'Channel feeds' : 'Versions'}</h3>
        <div role="radiogroup" aria-label={event || live ? 'Feeds' : 'Versions'} data-nav="list">
          {#each list as v (v.source)}
            {@render pick(
              v.label || (live || event ? 'Unnamed feed' : 'Unnamed version'),
              facts(v),
              v.rawName === v.label ? '' : v.rawName,
              v.source === playing,
              () => {
                close();
                if (v.source !== playing)
                  player.useSource(
                    v.source,
                    `Switching to ${v.label || (live || event ? 'another feed' : 'another version')}`,
                  );
              },
            )}
          {/each}
        </div>
        {#if live && !event}<p class="t-small ink-2">
            Quality is measured while a feed plays. Each one shows the provider's own name.
          </p>{/if}
      </section>
    {/if}
  </div>
</Sheet>

<style>
  .stack {
    display: grid;
    gap: var(--s24);
  }
  h3 {
    color: var(--ink-2);
    margin-bottom: var(--s8);
  }
  .pick {
    display: flex;
    align-items: flex-start;
    gap: var(--s8);
    width: calc(100% + 2 * var(--s8));
    min-height: var(--control);
    margin-inline: calc(-1 * var(--s8));
    padding: 0.4375rem var(--s8);
    border-radius: var(--round);
  }
  .pick:hover {
    background: var(--glass-2);
  }
  .tick {
    flex: none;
    width: 1.25rem;
    padding-top: 0.0625rem;
  }
  .words {
    display: grid;
    min-width: 0;
  }
  .raw {
    overflow-wrap: anywhere;
  }
  section p {
    margin-top: var(--s8);
  }
</style>
