<script lang="ts">
  import { notices } from '../lib/api';
  import { count, size } from '../lib/format/words';
  import { place } from '../lib/format/time';
  import { player } from '../lib/player';
  import { IconButton } from '../lib/ui';
  import { stage } from './stage.svelte';
  import { channels, codec, rate } from './words';

  /** Playback statistics, for whoever wants to know. Everything here is measured, except the line that says it is not. */
  const s = $derived(player.session);
  const f = $derived(player.facts);
  const q = $derived(s?.quality);
  const row = $derived(s?.variants?.find((v) => v.source === s.source) ?? s?.variants?.find((v) => v.best));
  const secs = (ms: number | undefined) => (ms === undefined ? undefined : `${(ms / 1000).toFixed(2)} seconds`);
  const rows = $derived.by(() => {
    if (!s || !q) return [];
    const out: [string, string | undefined][] = [
      [
        'Video',
        f.width
          ? [
              `${f.width} × ${f.height}`,
              f.fps ? `${f.fps} fps` : '',
              s.path.startsWith('converted') ? '' : codec(q.video),
            ]
              .filter(Boolean)
              .join(', ')
          : 'Audio only',
      ],
      ['Audio', [codec(q.audio), channels(q.channels)].filter(Boolean).join(', ')],
      ['Source video', s.line && s.here ? `${s.line}, ${codec(q.video)}` : undefined],
      ['This device', s.here],
      ['Bitrate', q.kbps ? `${rate(q.kbps)}${q.measured ? '' : ', as labeled'}` : undefined],
      ['Server speed', f.speed ? rate(f.speed / 1000) : undefined],
      ['Buffered', `${Math.round(f.ahead)} seconds`],
      ['Dropped frames', f.shown ? `${f.dropped} of ${count(f.shown)}` : undefined],
      ['Playback method', s.path],
      ['First frame', f.toPicture === undefined ? undefined : secs(f.toPicture)],
      [
        'Startup',
        [
          f.toAnswer !== undefined ? `response ${secs(f.toAnswer)}` : '',
          f.toBytes !== undefined ? `first data ${secs(f.toBytes)}` : '',
        ]
          .filter(Boolean)
          .join(', '),
      ],
      ['Behind live', player.isLive && player.growing ? place(player.behind) : undefined],
      [
        'Saved on server',
        player.film?.total
          ? `${size(player.film.have)} of ${size(player.film.total)}${player.film.fetching ? `, ${rate((player.film.bytesSec * 8) / 1000)}` : ''}${player.film.short ? ', not enough server storage for all of it' : ''}`
          : undefined,
      ],
      ['Source', row?.label],
      ['Provider label', row?.rawName],
    ];
    return out.filter((r): r is [string, string] => !!r[1]);
  });
  async function copy() {
    const text = [player.card?.title ?? '', ...rows.map(([k, v]) => `${k}: ${v}`), navigator.userAgent].join('\n');
    try {
      await navigator.clipboard.writeText(text);
      notices.say('Copied playback statistics.', { kind: 'good' });
    } catch (err) {
      console.info(err);
      notices.say('This browser blocked copying.', { kind: 'warn' });
    }
  }
  /** A number stays with its unit. */
  const whole = (v: string) =>
    v.length < 16 ? v.replace(/ /g, '\u00a0') : v.replace(/(\d) (?=\S{1,4}(?:\s|$))/g, '$1\u00a0');
</script>

<aside aria-label="Playback statistics" data-over-picture>
  <dl>
    {#each rows as [k, v] (k)}
      <div>
        <dt class="t-cell">{k}</dt>
        <dd class="t-cell num">{whole(v)}</dd>
      </div>
    {/each}
  </dl>
  <div class="do">
    <IconButton icon="copy" label="Copy playback statistics" size="s" kind="bare" onclick={() => void copy()} />
    <IconButton icon="close" label="Close" hint="i" size="s" kind="bare" onclick={() => (stage.nerd = false)} />
  </div>
</aside>

<style>
  aside {
    width: 21rem;
    max-width: calc(100vw - 2 * var(--s16));
    padding: var(--s8) var(--s4) var(--s12) var(--s16);
    border-radius: var(--round);
    background: var(--over);
    color: var(--over-ink);
    display: flex;
    gap: var(--s12);
    pointer-events: auto;
  }
  dl {
    flex: 1;
    min-width: 0;
    padding-top: var(--s4);
  }
  dl > div {
    display: grid;
    grid-template-columns: 7rem minmax(0, 1fr);
    gap: var(--s8);
    padding: 0.125rem 0;
  }
  dt {
    color: var(--over-ink-2);
  }
  dd {
    overflow-wrap: break-word;
  }
  .do {
    display: flex;
    flex-direction: column-reverse;
    justify-content: flex-end;
  }
  /* Large text on a narrow phone: a value stands under its name, and the two buttons over the list. */
  @media (max-width: 19rem) {
    aside {
      flex-direction: column;
    }
    dl > div {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .do {
      order: -1;
      flex-direction: row;
      justify-content: flex-end;
    }
  }
</style>
