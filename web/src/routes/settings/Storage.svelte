<script lang="ts">
  import { session } from '../../lib/api';
  import { keepFor } from '../../lib/format/choices';
  import { hourTime } from '../../lib/format/time';
  import { size } from '../../lib/format/words';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Progress, Select, Skeleton, Stepper, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';
  import { hours as inHours, minutes } from './units';

  /** The server's own disk: what is on it, how much it may hold, and when it fills itself. */
  const h = $derived(house.now);
  const GB = 1e9;
  /** The TV app gets the provider connection when it asks, so downloading keeps nobody waiting. */
  const sure = $derived(!!h?.source.hasTv && !h.source.tvProblem);
  const parts = $derived(
    h
      ? [
          { id: 'live', name: 'Live TV buffer', bytes: h.disk.reelBytes },
          { id: 'films', name: 'Movies and episodes', bytes: h.disk.filmBytes },
          { id: 'kept', name: 'Recordings', bytes: h.disk.keepBytes },
        ]
      : [],
  );
  const used = $derived(parts.reduce((n, p) => n + p.bytes, 0));
  const all = $derived(used + (h?.disk.freeBytes ?? 0));
  /** What the limits could still take, against what there is. */
  const wants = $derived(
    h ? Math.max(0, h.reelGb * GB - h.disk.reelBytes) + Math.max(0, h.filmGb * GB - h.disk.filmBytes) : 0,
  );
  const hour = (n: number) => hourTime(new Date(2026, 0, 1, n).getTime() / 1000, session.prefs.clock24);
  const hoursOfDay = $derived(Array.from({ length: 24 }, (_, i) => ({ value: i, label: hour(i) })));
  const QUALITY = [
    { value: 1500, label: 'Low (1.5 Mbps)', note: 'For a phone on a weak connection.' },
    { value: 3000, label: 'Medium (3 Mbps)' },
    { value: 5000, label: 'High (5 Mbps)' },
    { value: 8000, label: 'Very high (8 Mbps)', note: 'Needs a fast upload at home.' },
    { value: 0, label: 'Original quality', note: 'Not converted. Often too much for a home upload.' },
  ];
  const quality = $derived(
    !h || QUALITY.some((q) => q.value === h.awayKbps)
      ? QUALITY
      : [...QUALITY, { value: h.awayKbps, label: `${(h.awayKbps / 1000).toFixed(1)} Mbps`, note: 'Custom.' }],
  );
  const set = (c: Parameters<typeof house.set>[0]) => void house.set(c);
</script>

{#if h}
  <section>
    <Item id="disk">
      <div class="disk">
        <div
          class="bar"
          role="img"
          aria-label={`${parts.map((p) => `${p.name} ${size(p.bytes)}`).join(', ')}, ${size(h.disk.freeBytes)} free`}
        >
          {#each parts as p (p.id)}
            {#if p.bytes > 0}<span class={p.id} style:flex-grow={p.bytes / all}></span>{/if}
          {/each}
          <span class="free" style:flex-grow={h.disk.freeBytes / all}></span>
        </div>
        <dl class="num">
          {#each [...parts, { id: 'free', name: 'Free', bytes: h.disk.freeBytes }] as p (p.id)}
            <div>
              <dt class="t-small ink-2"><span class={p.id}></span>{p.name}</dt>
              <dd class="t-head">{size(p.bytes)}</dd>
            </div>
          {/each}
        </dl>
      </div>
      {#if h.disk.short}<p class="t-label over" role="alert">{h.disk.short}</p>{/if}
    </Item>
  </section>

  <section>
    <h2 class="t-head">Storage limits</h2>
    <Item id="reel">
      <!-- What is used of a limit is part of it: the line stands under both. -->
      <div class="with">
        <Stepper
          label="Live TV buffer"
          note="Space for pausing and rewinding live TV. The oldest video is removed first."
          value={h.reelGb}
          min={5}
          max={1000}
          step={h.reelGb >= 100 ? 50 : 5}
          words={(v) => `${v} GB`}
          onchange={(reelGb) => set({ reelGb })}
        />
        <div class="used">
          <Progress value={h.disk.reelBytes / (h.reelGb * GB)} label="Used by the live TV buffer" />
          <span class="t-small ink-2 num">{size(h.disk.reelBytes)} used</span>
        </div>
      </div>
      <Stepper
        label="Maximum rewind time"
        note="The space above limits it too."
        value={h.reelHours}
        min={1}
        max={24}
        words={inHours}
        onchange={(reelHours) => set({ reelHours })}
      />
    </Item>
    <Item id="films">
      <div class="with">
        <Stepper
          label="Movie and episode cache"
          note="When space runs low, what was watched longest ago is removed first."
          value={h.filmGb}
          min={10}
          max={5000}
          step={h.filmGb >= 500 ? 100 : h.filmGb >= 100 ? 50 : 10}
          words={(v) => `${v} GB`}
          onchange={(filmGb) => set({ filmGb })}
        />
        <div class="used">
          <Progress value={h.disk.filmBytes / (h.filmGb * GB)} label="Used by movies and episodes" />
          <span class="t-small ink-2 num">{size(h.disk.filmBytes)} used</span>
        </div>
      </div>
    </Item>
    {#if wants > h.disk.freeBytes}
      <p class="t-label over" role="alert">
        These limits are {size(wants - h.disk.freeBytes)} more than the disk has left, so old videos are removed sooner.
      </p>
    {/if}
    <p class="t-body ink-2">
      Recordings stay until you delete them, unless a number of days below or a series rule removes them.
    </p>
  </section>

  <section>
    <h2 class="t-head">Background downloads</h2>
    <Item id="ahead">
      <div class={{ with: h.fetchWhen === 'free' && !sure }}>
        <Select
          label="Download upcoming episodes and watchlist titles"
          note="A download pauses when someone needs the provider connection."
          value={h.fetchWhen ?? 'free'}
          options={[
            { value: 'free', label: 'When the connection is free' },
            {
              value: 'hours',
              label: 'On a schedule',
              note: 'Choose hours when other TV apps are unlikely to be playing.',
            },
            { value: 'never', label: 'Never' },
          ]}
          onchange={(fetchWhen) => set({ fetchWhen })}
        />
        {#if h.fetchWhen === 'free' && !sure}
          <p class="t-body ink-2">
            For now downloads run only from {hour(h.fetchFrom)} to {hour(h.fetchTo)}. Add the TV app's login under
            <a href={router.href('settings', { section: 'connection' })}>Provider connection</a> to let that app take priority
            instead.
          </p>
        {/if}
      </div>
      {#if h.fetchWhen === 'hours' || (h.fetchWhen === 'free' && !sure)}
        <div class="under">
          <Select
            label="Start time"
            note="By your server's clock."
            value={h.fetchFrom ?? 1}
            options={hoursOfDay}
            onchange={(fetchFrom) => set({ fetchFrom })}
          />
          <Select
            label="End time"
            value={h.fetchTo ?? 6}
            options={hoursOfDay}
            onchange={(fetchTo) => set({ fetchTo })}
          />
        </div>
      {/if}
    </Item>
    <Item id="details">
      <div class={{ with: h.details && !!h.ear }}>
        <Switch
          label="Download title details"
          note="Gets descriptions and cast from the provider, new and saved titles first. With background downloads on, it also checks overnight which language is spoken where a file doesn't say. It never interrupts what you watch. Progress is under About."
          checked={h.details}
          onchange={(details) => set({ details })}
        />
        {#if h.details && h.ear}
          <p class="t-body ink-2">{h.ear}</p>
        {/if}
      </div>
    </Item>
  </section>

  <section>
    <h2 class="t-head">Recordings</h2>
    <Item id="record-days">
      <Select
        label="Automatically delete one-time recordings"
        note="Counted from the recording, or from today for those already here. Never a series, a protected recording or one you are partway through."
        value={h.recordDays ?? 0}
        options={keepFor(h.recordDays ?? 0)}
        onchange={(recordDays) => set({ recordDays })}
      />
    </Item>
    <Item id="padding">
      <Stepper
        label="Start early"
        note="For new recordings."
        value={h.padStart ?? 0}
        min={0}
        max={Math.max(30, h.padStart ?? 0)}
        words={minutes}
        onchange={(padStart) => set({ padStart })}
      />
      <Stepper
        label="End late"
        note={`Live sports often need 30 minutes or more. A series starting from ${hour(22)} to before ${hour(5)} gets at least 10 extra minutes.`}
        value={h.padStop ?? 0}
        min={0}
        max={Math.max(120, h.padStop ?? 0)}
        step={5}
        words={minutes}
        onchange={(padStop) => set({ padStop })}
      />
      <!-- A game is sent with its own two times (lib/record.ts, lib/guide/games.svelte.ts), so these two say nothing to it. -->
      <p class="t-small ink-2 after">Games recorded from Events start 2 minutes early and end 30 minutes late.</p>
    </Item>
  </section>

  <section>
    <h2 class="t-head">Away from home</h2>
    <Item id="away">
      <Select
        label="Streaming quality away from home"
        note="Lower quality needs less upload speed at home."
        value={h.awayKbps}
        options={quality}
        onchange={(awayKbps) => set({ awayKbps })}
      />
    </Item>
  </section>
{:else if house.answer.error}
  <Unread why={house.answer.error.message} busy={house.answer.busy} again={() => house.answer.refresh()} />
{:else}
  <Skeleton kind="cell" h="1.5rem" /><Skeleton w="60%" /><Skeleton w="80%" />
{/if}

<style>
  .disk {
    display: grid;
    gap: var(--s16);
  }
  .bar {
    display: flex;
    gap: 2px;
    height: 1.5rem;
    border-radius: var(--cell);
    overflow: hidden;
  }
  /* A color for each, and a sliver is still seen. */
  .bar span {
    min-width: 4px;
  }
  .live {
    background: var(--news-mark);
  }
  .films {
    background: var(--film-mark);
  }
  .kept {
    background: var(--sport-mark);
  }
  .free {
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-2);
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s12) var(--s32);
  }
  dt {
    display: flex;
    align-items: center;
    gap: 0.4375rem;
  }
  dt span {
    width: 0.625rem;
    height: 0.625rem;
    border-radius: 2px;
  }
  .used {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s12);
  }
  /* The page draws a line under every setting. Here it goes under what belongs to the setting too. */
  div.with {
    padding-bottom: var(--s12);
    border-bottom: 1px solid var(--line-1);
  }
  div.with > :global(.setting) {
    border-bottom: 0;
  }
  /* Said of both, so it stands off the line under the second. */
  .after {
    margin-top: var(--s8);
  }
  .over {
    padding: var(--s12) var(--s16);
    border-radius: var(--round);
    background: var(--glass-1);
    box-shadow: inset 3px 0 var(--warn);
  }
  /* The hours depend on the choice above them: under it, set in. */
  .under {
    padding-left: var(--s24);
  }
</style>
