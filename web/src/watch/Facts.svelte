<script lang="ts">
  import { notices } from '../lib/api';
  import { count, size } from '../lib/format/words';
  import { place } from '../lib/format/time';
  import { player } from '../lib/player';
  import { IconButton } from '../lib/ui';
  import { stage } from './stage.svelte';
  import { channels, codec, rate } from './words';

  /** What the picture really is, for whoever wants to know. Everything here is measured, except the line that says it is not. */
  const s = $derived(player.session);
  const f = $derived(player.facts);
  const q = $derived(s?.quality);
  const row = $derived(s?.variants?.find((v) => v.source === s.source) ?? s?.variants?.find((v) => v.best));
  const secs = (ms: number | undefined) => (ms === undefined ? undefined : `${(ms / 1000).toFixed(2)} s`);
  const rows = $derived.by(() => {
    if (!s || !q) return [];
    const out: [string, string | undefined][] = [
      [
        'Picture',
        f.width
          ? [
              `${f.width} by ${f.height}`,
              f.fps ? `${f.fps} fps` : '',
              s.path.startsWith('converted') ? '' : codec(q.video),
            ]
              .filter(Boolean)
              .join(', ')
          : 'Sound only',
      ],
      ['Sound', [codec(q.audio), channels(q.channels)].filter(Boolean).join(', ')],
      ['Comes in as', s.line && s.here ? `${s.line}, ${codec(q.video)}` : undefined],
      ['This screen', s.here],
      ['Bitrate', q.kbps ? `${rate(q.kbps)}${q.measured ? '' : ', as claimed'}` : undefined],
      ['From the house', f.speed ? `at ${rate(f.speed / 1000)}` : undefined],
      ['Ready to play', `${Math.round(f.ahead)} s`],
      ['Dropped', f.shown ? `${f.dropped} of ${count(f.shown)} pictures` : undefined],
      ['Delivered', s.path],
      ['Press to picture', f.toPicture === undefined ? undefined : secs(f.toPicture)],
      [
        'On the way',
        [
          f.toAnswer !== undefined ? `answer ${secs(f.toAnswer)}` : '',
          f.toBytes !== undefined ? `first bytes ${secs(f.toBytes)}` : '',
        ]
          .filter(Boolean)
          .join(', '),
      ],
      ['Behind live', player.isLive && player.growing ? place(player.behind) : undefined],
      [
        'In the house',
        player.film?.total
          ? `${size(player.film.have)} of ${size(player.film.total)}${player.film.fetching ? `, ${rate((player.film.bytesSec * 8) / 1000)}` : ''}${player.film.short ? ', no room on the disk for all of it' : ''}`
          : undefined,
      ],
      ['Source', row?.label],
      ['The provider says', row?.rawName],
    ];
    return out.filter((r): r is [string, string] => !!r[1]);
  });
  async function copy() {
    const text = [player.card?.title ?? '', ...rows.map(([k, v]) => `${k}: ${v}`), navigator.userAgent].join('\n');
    try {
      await navigator.clipboard.writeText(text);
      notices.say('Copied.', { kind: 'good' });
    } catch (err) {
      console.info(err);
      notices.say("This browser won't let the page copy.", { kind: 'warn' });
    }
  }
  /** A number stays with its unit. */
  const whole = (v: string) =>
    v.length < 16 ? v.replace(/ /g, '\u00a0') : v.replace(/(\d) (?=\S{1,4}(?:\s|$))/g, '$1\u00a0');
</script>

<aside aria-label="What the picture really is">
  <dl>
    {#each rows as [k, v] (k)}
      <div>
        <dt class="t-cell">{k}</dt>
        <dd class="t-cell num">{whole(v)}</dd>
      </div>
    {/each}
  </dl>
  <div class="do">
    <IconButton icon="copy" label="Copy all of this" size="s" kind="bare" onclick={() => void copy()} />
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
    gap: var(--s4);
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
</style>
