<script lang="ts">
  import { ApiError, BASE, notices, session, type Subtitle, type SubtitleOffers, type Subtitles } from '../lib/api';
  import { later } from '../lib/api/later';
  import { langName } from '../lib/format/langs';
  import { look } from '../lib/look.svelte';
  import { Button, Chips, Select, Sheet, Skeleton } from '../lib/ui';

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
  const read = () => later.subtitles(of).then((s) => (kept = s), notices.fail);
  $effect(() => {
    if (!open) return;
    offers = undefined;
    trouble = '';
    sure = 0;
    void read();
  });
  const mine = $derived(kept?.languages ?? []);
  const chosen = $derived(lang || mine[0] || 'en');
  const spoken = $derived(fileLang || mine[0] || '');
  const COMMON = ['en', 'es', 'fr', 'de', 'it', 'pt', 'nl', 'pl', 'sv', 'da', 'no', 'fi', 'el', 'tr', 'ru', 'uk'];
  const MORE = ['cs', 'hu', 'ro', 'bg', 'hr', 'he', 'ar', 'fa', 'hi', 'th', 'vi', 'id', 'ja', 'ko', 'zh'];
  const languages = $derived([...new Set([...mine, ...COMMON, ...MORE])]);
  const page = $derived(
    new URL(`${BASE}title/${encodeURIComponent(key.split('/')[0]!)}?subtitles=1`, location.origin).href,
  );
  const about = (s: Subtitle) =>
    [
      s.lang ? langName(s.lang) : 'Language not said',
      s.hearing ? 'for the hard of hearing' : '',
      s.machine ? 'machine translated' : '',
      s.online ? 'from OpenSubtitles' : '',
      s.shift ? `${Math.abs(s.shift / 1000).toFixed(1)} s ${s.shift > 0 ? 'later' : 'sooner'}` : '',
    ]
      .filter(Boolean)
      .join(', ');

  async function doing(what: string, run: () => Promise<void>) {
    busy = what;
    trouble = '';
    try {
      await run();
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      trouble = err.message;
    } finally {
      busy = '';
    }
  }

  async function picked() {
    const file = picker?.files?.[0];
    if (picker) picker.value = ''; // the same one can be chosen again
    if (!file) return;
    if (file.size > 5 << 20) return void (trouble = 'That file is too large for subtitles. 5 MB is the most.');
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
      offers = await later.findSubtitles(key, chosen, source);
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

<Sheet bind:open title={`Subtitles for ${title}`} size="m" {over}>
  <div class="stack">
    <section aria-label="In the house">
      {#if !kept}
        <Skeleton kind="text" w="14rem" />
      {:else if !kept.items.length}
        <p class="t-body ink-2">
          None added yet. The ones that came with the picture are under Subtitles in the player.
        </p>
      {:else}
        <ul>
          {#each kept.items as s (s.id)}
            <li data-nav="row">
              <p class="t-label cut">{s.name}</p>
              <p class="t-small ink-2">{about(s)}</p>
              {#if kept.change}
                <div class="row">
                  <Button kind="quiet" size="s" disabled={!!busy} onclick={() => void move(s, -500)}>Sooner</Button>
                  <Button kind="quiet" size="s" disabled={!!busy} onclick={() => void move(s, 500)}>Later</Button>
                  <Button kind="quiet" size="s" icon="trash" disabled={!!busy} onclick={() => void remove(s)}>
                    {sure === s.id ? 'Remove for everybody' : 'Remove'}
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
        <h3 id="subs-file" class="t-label ink-2">From a file</h3>
        {#if look.tv}
          <p class="t-body ink-2">
            A TV has no files to choose from. On a phone or a computer, open <strong class="wrap">{page}</strong> and add
            the file there.
          </p>
        {:else}
          <p class="t-small ink-2">.srt, .vtt, .ass or .ssa. It is kept here for every screen.</p>
          <div class="row">
            <Select
              label="Language of the file"
              value={fileLang === 'none' ? 'none' : spoken}
              onchange={(v) => (fileLang = v)}
              options={[
                ...languages.map((l) => ({ value: l, label: langName(l) })),
                { value: 'none', label: 'Not sure' },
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
            label="Language to search for"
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
            <p class="t-body ink-2">Nothing was found. Try any language.</p>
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
                        o.match ? 'made for this file' : '',
                        o.hearing ? 'for the hard of hearing' : '',
                        o.machine ? 'machine translated' : '',
                        o.ai ? 'AI translated' : '',
                        o.foreign ? 'foreign parts only' : '',
                        o.fps ? `made for ${o.fps} frames a second` : '',
                      ]
                        .filter(Boolean)
                        .join(', ')}
                    </p>
                  </div>
                  {#if o.kept}
                    <span class="t-small ink-2">In the house</span>
                  {:else}
                    <Button size="s" busy={busy === o.id} disabled={!!busy} onclick={() => void get(o.id)}>Get</Button>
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
            To search here, a grown-up adds the house's OpenSubtitles key under Settings, Online services.
          </p>
        {/if}
      </section>
    {:else if session.kid}
      <p class="t-small ink-2">A grown-up can add or change these.</p>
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
