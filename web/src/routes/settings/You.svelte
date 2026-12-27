<script lang="ts">
  import { data, session } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { COMMON_LANGS, langName } from '../../lib/format/langs';
  import { stillChoices } from '../../lib/format/choices';
  import { Picks, Select, Stepper, Switch } from '../../lib/ui';
  import GuideLists from './GuideLists.svelte';
  import Item from './Item.svelte';
  import ThemePicker from './ThemePicker.svelte';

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
  <h2 class="t-head">Look</h2>
  <Item id="theme"><ThemePicker value={p.theme} onchange={(theme) => set({ theme })} /></Item>
  <Item id="density">
    <Select
      label="Spacing"
      value={p.density}
      options={[
        { value: 'auto', label: 'Fits the screen' },
        { value: 'compact', label: 'Compact', note: 'More rows and posters at once' },
        { value: 'comfortable', label: 'Comfortable', note: 'More room to press' },
      ]}
      onchange={(density) => set({ density })}
    />
  </Item>
  <Item id="clock">
    <Switch
      checked={p.clock24}
      label="24-hour clock"
      note="20:30 instead of 8:30 PM"
      onchange={(clock24) => set({ clock24 })}
    />
  </Item>
</section>

<section>
  <h2 class="t-head">Picture and sound</h2>
  <Item id="picture">
    <Select
      label="Picture"
      value={p.picture}
      options={[
        { value: 'best', label: 'The best there is', note: '4K and HDR when the screen shows them' },
        { value: '1080', label: 'Full HD is enough', note: 'Comes in faster and takes less room' },
        { value: 'save', label: 'Save data', note: '720p, about 3 Mbps' },
      ]}
      onchange={(picture) => set({ picture })}
    />
  </Item>
  <Item id="sound">
    <Select
      label="Sound"
      value={p.sound}
      options={[
        { value: 'surround', label: 'Surround when there is', note: '5.1 on a screen with more than two loudspeakers' },
        {
          value: 'always',
          label: 'Always surround',
          note: 'Also where the browser counts two loudspeakers, as it does with some receivers',
        },
        { value: 'stereo', label: 'Always stereo', note: 'Voices stay clear on small loudspeakers' },
      ]}
      onchange={(sound) => set({ sound })}
    />
  </Item>
</section>

<section>
  <h2 class="t-head">Languages and subtitles</h2>
  <Item id="languages" title="Languages you watch in" note="The first one is picked first when a movie has several.">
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
      label="What lists show"
      value={p.follow}
      options={[
        { value: 'all', label: 'Everything', note: 'Whatever language it is in' },
        {
          value: 'read',
          label: 'Spoken or subtitled in my languages',
          note: 'The usual. Leaves out what you could not follow',
        },
        {
          value: 'spoken',
          label: 'Only what is spoken in my languages',
          note: 'Dubbed counts, subtitles alone do not',
        },
      ]}
      onchange={(follow) => set({ follow })}
    />
  </Item>
  {#if p.subtitles !== 'off' && p.subtitles !== 'auto'}
    <Item id="subtitles-when">
      <Select
        label="When subtitles are on"
        value={p.subtitlesWhen}
        options={[
          { value: 'always', label: 'Always' },
          { value: 'foreign', label: 'Only for foreign speech', note: 'When nobody speaks a language you watch in' },
        ]}
        onchange={(subtitlesWhen) => set({ subtitlesWhen })}
      />
    </Item>
  {/if}
  <Item id="subtitles">
    <Select
      label="Subtitles"
      value={p.subtitles}
      options={[
        { value: 'off', label: 'Off', note: 'Until you turn them on' },
        { value: 'auto', label: 'When they help', note: 'For parts in a language you did not choose' },
        ...spoken.map((l) => ({ value: l, label: langName(l) })),
      ]}
      onchange={(subtitles) => set({ subtitles })}
    />
  </Item>
  <Item id="subtitle-size">
    <Stepper
      label="Subtitle size"
      value={p.subtitleSize}
      min={50}
      max={250}
      step={25}
      words={(v) => `${v}%`}
      onchange={(subtitleSize) => set({ subtitleSize })}
    />
    <div class="sample" aria-hidden="true"><span style:--size={p.subtitleSize / 100}>This is how they look.</span></div>
  </Item>
</section>

<section>
  <h2 class="t-head">Playing</h2>
  <Item id="next">
    <Switch
      checked={p.autoNext}
      label="Play the next episode"
      note="With ten seconds to say no"
      onchange={(autoNext) => set({ autoNext })}
    />
  </Item>
  <Item id="skip">
    <Stepper
      label="Skip back"
      value={p.skipBack}
      min={5}
      max={60}
      step={5}
      words={(v) => `${v} s`}
      onchange={(skipBack) => set({ skipBack })}
    />
    <Stepper
      label="Skip ahead"
      value={p.skipAhead}
      min={5}
      max={120}
      step={5}
      words={(v) => `${v} s`}
      onchange={(skipAhead) => set({ skipAhead })}
    />
  </Item>
  <Item id="resume">
    <Switch
      checked={p.resumeLive}
      label="Open on the last channel"
      note="Starts playing as soon as Tallylamp opens, when the line is free"
      onchange={(resumeLive) => set({ resumeLive })}
    />
  </Item>
  <Item id="still">
    <Select
      label="Still watching?"
      value={String(p.stillMinutes ? -p.stillMinutes : p.stillHours)}
      options={stillChoices}
      onchange={(v) => set(Number(v) < 0 ? { stillMinutes: -Number(v) } : { stillHours: Number(v), stillMinutes: 0 })}
    />
    <p class="t-small ink-2">
      Asked when nobody has pressed anything for that long, and it stops unless somebody answers.
    </p>
  </Item>
  <Item id="spoilers">
    <Switch
      checked={p.spoilers}
      label="Show scores"
      note="Off: results are taken out of the names of games"
      onchange={(spoilers) => set({ spoilers })}
    />
  </Item>
</section>
<GuideLists />

<style>
  .sample {
    display: grid;
    place-items: end center;
    height: 7rem;
    margin-top: var(--s8);
    padding: var(--s12);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: linear-gradient(var(--docs-lit), var(--docs-wash));
    overflow: hidden;
  }
  .sample span {
    padding: 0.125em 0.375em;
    background: var(--over);
    color: var(--over-ink);
    font-size: calc(var(--t-body) * var(--size)); /* tokens-ok: the size being chosen */
    line-height: 1.3;
    white-space: nowrap;
  }
</style>
