<script lang="ts">
  import { untrack } from 'svelte';
  import { ApiError, BASE, notices, session, type Subtitle, type SubtitleOffers, type Subtitles } from '../lib/api';
  import { later } from '../lib/api/later';
  import { langName } from '../lib/format/langs';
  import { look } from '../lib/look.svelte';
  import { Button, Chips, Pending, Select, Sheet, Skeleton } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  /**
   * The subtitles the house keeps for a film or an episode: what is here, a file of one's own, and a search at
   * OpenSubtitles. A TV has no file picker, so it shows the way for a phone.
   */
  interface Props {
    open: boolean;
    /** A film or an episode. */
    key: string;
    title: string;
    /** The copy that plays, so that an offer can be held against it. */
    source?: string | undefined;
    over?: boolean;
    /** Something was added that the player can switch to. */
    onadded?: ((s: Subtitle) => void) | undefined;
  }
  let { open = $bindable(), key, title, source, over = false, onadded }: Props = $props();

  let kept = $state.raw<Subtitles>();
  let offers = $state.raw<SubtitleOffers>();
  let lang = $state('');
  let fileLang = $state('');
  let busy = $state('');
  let trouble = $state('');
  let sure = $state(0);
  let picker = $state<HTMLInputElement>();

  // The title page reads itself anew when something is added. The key it passes is the same then, and what was found stays:
  // everything the effect below reads of it goes through here, which only tells of another key.
  const of = $derived(key);
  let unread = $state('');
  // The sheet is one for every episode: an answer that comes once it is of another title is let go.
  const read = () => {
    unread = '';
    const asked = of;
    return later.subtitles(asked).then(
      (s) => void (asked === of && (kept = s)),
      (e: Error) => void (asked === of && (kept ? notices.fail(e) : (unread = e.message))),
    );
  };
  let had = '';
  $effect(() => {
    if (!open) return;
    offers = undefined;
    trouble = '';
    sure = 0;
    if (had !== of) kept = undefined; // another title's subtitles are not shown for this one
    had = of;
    void untrack(read);
  });
  const mine = $derived(kept?.languages ?? []);
  const chosen = $derived(lang || mine[0] || 'en');
  const COMMON = ['en', 'es', 'fr', 'de', 'it', 'pt', 'nl', 'pl', 'sv', 'da', 'no', 'fi', 'el', 'tr', 'ru', 'uk'];
  const MORE = ['cs', 'hu', 'ro', 'bg', 'hr', 'he', 'ar', 'fa', 'hi', 'th', 'vi', 'id', 'ja', 'ko', 'zh'];
  const languages = $derived([...new Set([...mine, ...COMMON, ...MORE])]);
  const page = $derived(
    new URL(`${BASE}title/${encodeURIComponent(key.split('/')[0]!)}?subtitles=1`, location.origin).href,
  );
  const about = (s: Subtitle) =>
    [
      s.lang ? langName(s.lang) : 'Unknown language',
      s.hearing ? 'for the hard of hearing' : '',
      s.machine ? 'machine translated' : '',
      s.online ? 'from OpenSubtitles' : '',
      s.shift ? `${Math.abs(s.shift / 1000).toFixed(1)} seconds ${s.shift > 0 ? 'later' : 'earlier'}` : '',
    ]
      .filter(Boolean)
      .join(', ');

  const pending = new Pending();
  const doing = (what: string, run: () => Promise<void>) => pending.track(send(what, run));
  async function send(what: string, run: () => Promise<void>): Promise<boolean> {
    busy = what;
    trouble = '';
    try {
      await run();
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      trouble = err.message;
      return false;
    } finally {
      busy = '';
    }
  }

  async function picked() {
    const file = picker?.files?.[0];
    if (picker) picker.value = ''; // the same one can be chosen again
    if (!file) return;
    if (file.size > 5 << 20) return void (trouble = 'That file is too large. Subtitle files can be up to 5 MB.');
    await doing('file', async () => {
      const data = await new Promise<string>((resolve, reject) => {
        const r = new FileReader();
        r.onload = () => resolve(String(r.result).split(',', 2)[1] ?? '');
        r.onerror = () => reject(r.error ?? new Error('unreadable'));
        r.readAsDataURL(file);
      });
      // Not chosen: the server goes by the file's name, else the language this person watches in.
      const added = await later.addSubtitle(key, { name: file.name, lang: fileLang, data });
      await read();
      onadded?.(added);
    });
  }

  const search = () =>
    doing('search', async () => {
      const asked = of;
      const got = await later.findSubtitles(asked, chosen, source);
      if (asked === of) offers = got;
    });
  const get = (id: string) =>
    doing(id, async () => {
      const added = await later.fetchSubtitle(key, id);
      await read();
      offers = offers && {
        ...offers,
        left: offers.left === undefined ? undefined : Math.max(0, offers.left - 1),
        items: offers.items.map((o) => (o.id === id ? { ...o, kept: added.id } : o)),
      };
      onadded?.(added);
    });
  const move = (s: Subtitle, by: number) =>
    doing(`move${s.id}`, async () => {
      await later.editSubtitle(s.id, { shift: (s.shift ?? 0) + by });
      await read();
    });
  async function remove(s: Subtitle) {
    if (sure !== s.id) return void (sure = s.id);
    await doing(`remove${s.id}`, async () => {
      await later.removeSubtitle(s.id);
      sure = 0;
      offers = undefined;
      await read();
    });
  }
  const day = $derived(
    offers?.left === undefined
      ? ''
      : `${offers.left}${offers.allowed ? ` of ${offers.allowed}` : ''} ${offers.left === 1 ? 'download' : 'downloads'} left today`,
  );
</script>

<Sheet bind:open title={`Subtitles for ${title}`} size="m" {over} settle={pending.settle}>
  <div class="stack">
    <section aria-label="Saved subtitles">
      {#if !kept && unread}
        <Unread title="Couldn't load the subtitles" why={unread} again={read} />
      {:else if !kept}
        <Skeleton kind="text" w="14rem" />
      {:else if !kept.items.length}
        <p class="t-body ink-2">
          No subtitles added. Subtitles included with the video are under Subtitles and audio in the player.
        </p>
      {:else}
        <ul>
          {#each kept.items as s (s.id)}
            <li data-nav="row">
              <p class="t-label cut">{s.name}</p>
              <p class="t-small ink-2">{about(s)}</p>
              {#if kept.change}
                <div class="row">
                  <Button kind="quiet" size="s" disabled={!!busy} onclick={() => void move(s, -500)}>
                    0.5 seconds earlier
                  </Button>
                  <Button kind="quiet" size="s" disabled={!!busy} onclick={() => void move(s, 500)}>
                    0.5 seconds later
                  </Button>
                  <Button kind="quiet" size="s" icon="trash" disabled={!!busy} onclick={() => void remove(s)}>
                    {sure === s.id ? 'Remove for everyone' : 'Remove'}
                  </Button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    {#if trouble}<p class="t-body warn" role="alert">{trouble}</p>{/if}

    {#if kept?.change}
      <section aria-labelledby="subs-file">
        <h3 id="subs-file" class="t-label ink-2">Upload a file</h3>
        {#if look.tv}
          <p class="t-body ink-2">
            To upload subtitles from a phone or computer, open <strong class="wrap">{page}</strong> on that device.
          </p>
        {:else}
          <p class="t-small ink-2">SRT, VTT, ASS or SSA. Every device on this server can use it.</p>
          <div class="row">
            <Select
              label="Subtitle language"
              value={fileLang || 'auto'}
              onchange={(v) => (fileLang = v === 'auto' ? '' : v)}
              options={[
                { value: 'auto', label: 'Automatic', note: "By the file's name, or else the language you watch in." },
                ...languages.map((l) => ({ value: l, label: langName(l) })),
                { value: 'none', label: 'Unknown language' },
              ]}
            />
            <Button icon="plus" busy={busy === 'file'} onclick={() => picker?.click()}>Add a subtitle file</Button>
          </div>
          <input bind:this={picker} type="file" accept=".srt,.vtt,.ass,.ssa" hidden onchange={() => void picked()} />
        {/if}
      </section>

      <section aria-labelledby="subs-online">
        <h3 id="subs-online" class="t-label ink-2">OpenSubtitles</h3>
        {#if kept.find}
          <Chips
            label="Search language"
            wrap
            chips={[...mine.map((l) => ({ value: l, label: langName(l) })), { value: 'all', label: 'Any language' }]}
            value={chosen}
            onchange={(v) => ((lang = v), (offers = undefined))}
          />
          <div class="row">
            <Button icon="search" busy={busy === 'search'} onclick={() => void search()}>Search</Button>
            {#if day}<p class="t-small ink-2" role="status">{day}</p>{/if}
          </div>
          {#if offers && !offers.items.length}
            <p class="t-body ink-2">No results. Try any language.</p>
          {:else if offers}
            <ul>
              {#each offers.items as o (o.id)}
                <li class="offer" data-nav="row">
                  <div>
                    <p class="t-label wrap">{o.release}</p>
                    <p class="t-small ink-2">
                      {[
                        langName(o.lang.slice(0, 2)),
                        `${o.downloads.toLocaleString('en-US')} downloads`,
                        o.match ? 'matches this file' : '',
                        o.hearing ? 'for the hard of hearing' : '',
                        o.machine ? 'machine translated' : '',
                        o.ai ? 'AI translated' : '',
                        o.foreign ? 'foreign parts only' : '',
                        o.fps ? `made for ${o.fps} frames per second` : '',
                      ]
                        .filter(Boolean)
                        .join(', ')}
                    </p>
                  </div>
                  {#if o.kept}
                    <span class="t-small ink-2">Saved on server</span>
                  {:else}
                    <Button size="s" busy={busy === o.id} disabled={!!busy} onclick={() => void get(o.id)}>
                      Download
                    </Button>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
          <p class="t-small ink-2">
            Subtitles provided by <a href="https://opensubtitles.com" target="_blank" rel="noreferrer">
              OpenSubtitles.com
            </a>
          </p>
        {:else}
          <p class="t-small ink-2">
            To search here, an adult adds an OpenSubtitles key in Settings, under Online services.
          </p>
        {/if}
      </section>
    {:else if session.kid}
      <p class="t-small ink-2">An adult can add or change subtitles.</p>
    {/if}
  </div>
</Sheet>

<style>
  .stack {
    display: grid;
    gap: var(--s24);
  }
  section {
    display: grid;
    gap: var(--s8);
  }
  ul {
    display: grid;
    gap: var(--s12);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: var(--s8);
  }
  .offer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
  }
  .offer > div {
    min-width: 0;
  }
  .offer > :global(button) {
    flex: none;
  }
  .wrap {
    overflow-wrap: anywhere;
  }
  .warn {
    color: var(--warn);
  }
</style>
