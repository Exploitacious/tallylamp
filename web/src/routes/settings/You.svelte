<script lang="ts">
  import { data, session } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { COMMON_LANGS, langName } from '../../lib/format/langs';
  import { stillChoices, subtitleSizeStepper as size } from '../../lib/format/choices';
  import { Picks, Select, Stepper, Switch } from '../../lib/ui';
  import { shows } from './facts.svelte';
  import GuideLists from './GuideLists.svelte';
  import Item from './Item.svelte';
  import ThemePicker from './ThemePicker.svelte';
  import { seconds } from './units';

  /** What belongs to a person and follows them to every screen. */
  const p = $derived(session.prefs);
  const set = setPrefs;
  /** What the shelves really have, most first; the common ones until they answer. */
  const films = $derived(data.browse('films', { limit: 60 }).data);
  const langs = $derived.by(() => {
    const found = films?.langs?.map((l) => ({ id: l.id, name: l.name || langName(l.id) })) ?? [];
    const have = new Set(found.map((l) => l.id));
    return [...found, ...COMMON_LANGS.filter((id) => !have.has(id)).map((id) => ({ id, name: langName(id) }))];
  });
  const spoken = $derived([...new Set([...p.languages, ...COMMON_LANGS])]);
</script>

<section>
  <h2 class="t-head">Appearance</h2>
  <Item id="theme"><ThemePicker value={p.theme} onchange={(theme) => set({ theme })} /></Item>
  <Item id="density">
    <Select
      label="Spacing"
      note="The space between controls and rows."
      value={p.density}
      options={[
        { value: 'auto', label: 'Automatic' },
        { value: 'compact', label: 'Compact', note: 'Fits more rows at once.' },
        { value: 'comfortable', label: 'Comfortable', note: 'Easier to tap.' },
      ]}
      onchange={(density) => set({ density })}
    />
  </Item>
  <Item id="clock">
    <Switch
      checked={p.clock24}
      label="24-hour clock"
      note="20:30 instead of 8:30 PM."
      onchange={(clock24) => set({ clock24 })}
    />
  </Item>
</section>

<section>
  <h2 class="t-head">Video and audio</h2>
  <Item id="picture">
    <Select
      label="Video quality"
      note="Higher resolutions use more data."
      value={p.picture}
      options={[
        { value: 'best', label: 'Best available', note: '4K and HDR when this device can show them.' },
        { value: '1080', label: 'Up to 1080p', note: 'Starts faster on a slow network.' },
        { value: 'save', label: 'Data saver', note: 'Converts streams above 3.5 Mbps to 720p.' },
      ]}
      onchange={(picture) => set({ picture })}
    />
  </Item>
  <Item id="sound">
    <Select
      label="Preferred audio format"
      value={p.sound}
      options={[
        { value: 'surround', label: 'Automatic', note: 'Surround audio when the device supports it.' },
        { value: 'always', label: 'Prefer surround', note: "For a receiver the browser doesn't detect." },
        { value: 'stereo', label: 'Stereo', note: 'Two audio channels. Voices stay clear on small speakers.' },
      ]}
      onchange={(sound) => set({ sound })}
    />
  </Item>
</section>

<section>
  <h2 class="t-head">Languages and subtitles</h2>
  <Item
    id="languages"
    title="Preferred languages"
    note="In order of preference. A movie with several audio tracks starts in the first of these it has."
  >
    <Picks
      label="Languages"
      options={langs}
      value={p.languages}
      least={1}
      few={10}
      onchange={(languages) => set({ languages })}
    />
  </Item>
  <Item id="follow">
    <Select
      label="Languages in browse lists"
      note="Which movies and shows appear when browsing. Search still finds everything."
      value={p.follow}
      options={[
        { value: 'all', label: 'All languages', note: 'Every movie and show.' },
        { value: 'read', label: 'Preferred audio or subtitles', note: 'Titles you can follow in either way.' },
        { value: 'spoken', label: 'Preferred audio only', note: "Dubbed audio counts. Subtitles alone don't." },
      ]}
      onchange={(follow) => set({ follow })}
    />
  </Item>
  <Item id="subtitles">
    <Select
      label="Subtitles"
      note="If the audio is in a language you haven’t selected, Automatic shows subtitles in your first preferred language when available."
      value={p.subtitles}
      options={[
        { value: 'off', label: 'Off', note: 'Videos start without subtitles.' },
        { value: 'auto', label: 'Automatic' },
        ...spoken.map((l) => ({ value: l, label: langName(l) })),
      ]}
      onchange={(subtitles) => set({ subtitles })}
    />
  </Item>
  {#if shows('subtitles-when')}
    <div class="under">
      <Item id="subtitles-when">
        <Select
          label="Show subtitles"
          note="Show subtitles every time or only when the audio language isn’t on your preferred list."
          value={p.subtitlesWhen}
          options={[
            { value: 'always', label: 'Always' },
            { value: 'foreign', label: 'Only for other languages' },
          ]}
          onchange={(subtitlesWhen) => set({ subtitlesWhen })}
        />
      </Item>
    </div>
  {/if}
  <Item id="subtitle-size">
    <Stepper
      label={size.label}
      min={size.min}
      max={size.max}
      step={size.step}
      words={size.words}
      value={p.subtitleSize}
      onchange={(subtitleSize) => set({ subtitleSize })}
    />
  </Item>
  <Item id="subtitle-back">
    <Select
      label="Subtitle background"
      value={p.subtitleBack || 'box'}
      options={[
        { value: 'box', label: 'Translucent box' },
        { value: 'solid', label: 'Solid black' },
        { value: 'none', label: 'Outline only' },
      ]}
      onchange={(subtitleBack) => set({ subtitleBack })}
    />
    <div class="sample" aria-hidden="true">
      <span class={p.subtitleBack || 'box'} style:--size={p.subtitleSize / 100}>Sample subtitles</span>
    </div>
  </Item>
</section>

<section>
  <h2 class="t-head">Playback</h2>
  <Item id="next">
    <Switch
      checked={p.autoNext}
      label="Autoplay next episode"
      note="After a 10-second countdown, which you can cancel."
      onchange={(autoNext) => set({ autoNext })}
    />
  </Item>
  <Item id="skip">
    <Stepper
      label="Skip back"
      note="How far the rewind button jumps."
      value={p.skipBack}
      min={5}
      max={Math.max(120, p.skipBack)}
      step={5}
      words={seconds}
      onchange={(skipBack) => set({ skipBack })}
    />
    <Stepper
      label="Skip forward"
      note="How far the fast-forward button jumps."
      value={p.skipAhead}
      min={5}
      max={Math.max(120, p.skipAhead)}
      step={5}
      words={seconds}
      onchange={(skipAhead) => set({ skipAhead })}
    />
  </Item>
  <Item id="resume">
    <Switch
      checked={p.resumeLive}
      label="Play last channel at startup"
      note="When Tallylamp opens, if nothing else is using the provider connection."
      onchange={(resumeLive) => set({ resumeLive })}
    />
  </Item>
  <Item id="still">
    <Select
      label="Inactivity timer"
      note="Asks “Still watching?” after this long without a button press. Playback stops if nobody answers."
      value={String(p.stillMinutes ? -p.stillMinutes : p.stillHours)}
      options={stillChoices}
      onchange={(v) => set(Number(v) < 0 ? { stillMinutes: -Number(v) } : { stillHours: Number(v), stillMinutes: 0 })}
    />
  </Item>
</section>
<GuideLists />

<style>
  /* What depends on the setting above it stands under it, set in. */
  .under {
    padding-left: var(--s24);
  }
  .sample {
    display: grid;
    place-items: end center;
    min-height: 7rem;
    min-width: 0;
    margin-top: var(--s8);
    padding: var(--s12);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: linear-gradient(var(--docs-lit), var(--docs-wash));
  }
  /* The size being chosen, as large as it gets: it wraps, so that nothing leaves the page. */
  .sample span {
    padding: 0.125em 0.375em;
    color: var(--over-ink);
    font-size: calc(var(--t-body) * var(--size)); /* tokens-ok: the size being chosen */
    line-height: 1.3;
    text-align: center;
    overflow-wrap: anywhere;
  }
  .box {
    background: var(--over);
  }
  .solid {
    background: var(--video);
  }
  .none {
    text-shadow:
      0 0 0.12em var(--video),
      0 0.05em 0.18em var(--video),
      0 0 0.5em var(--video);
  }
</style>
