<script lang="ts">
  import { size } from '../../lib/format/words';
  import { keepFor } from '../../lib/format/choices';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Progress, Select, Skeleton, Stepper, Switch } from '../../lib/ui';
  import Item from './Item.svelte';

  /** The house's own disk: what is on it, how much it may hold, and when it fills itself. */
  const h = $derived(house.now);
  const GB = 1e9;
  /** The TV gets the line when it asks, so bringing things in keeps nobody waiting. */
  const sure = $derived(!!h?.source.hasTv && !h.source.tvProblem);
  const parts = $derived(
    h
      ? [
          { id: 'live', name: 'Live TV', bytes: h.disk.reelBytes },
          { id: 'films', name: 'Movies and episodes', bytes: h.disk.filmBytes },
          { id: 'kept', name: 'Recordings', bytes: h.disk.keepBytes },
        ]
      : [],
  );
  const used = $derived(parts.reduce((n, p) => n + p.bytes, 0));
  const all = $derived(used + (h?.disk.freeBytes ?? 0));
  /** What the budgets could still take, against what there is. */
  const wants = $derived(
    h ? Math.max(0, h.reelGb * GB - h.disk.reelBytes) + Math.max(0, h.filmGb * GB - h.disk.filmBytes) : 0,
  );
  const hour = (n: number) =>
    new Intl.DateTimeFormat('en-US', { hour: 'numeric' }).format(new Date(2026, 0, 1, n)).replace(/\u202f/g, ' ');
  const hours = Array.from({ length: 24 }, (_, i) => ({ value: i, label: hour(i) }));
  const QUALITY = [
    { value: 1500, label: 'Low', note: '1.5 Mbps. A phone on a weak connection' },
    { value: 3000, label: 'Medium', note: '3 Mbps' },
    { value: 5000, label: 'High', note: '5 Mbps' },
    { value: 8000, label: 'Very high', note: '8 Mbps. Needs a good upload at home' },
    { value: 0, label: 'As it is', note: 'No conversion. Often too much for a home upload' },
  ];
  const quality = $derived(
    !h || QUALITY.some((q) => q.value === h.awayKbps)
      ? QUALITY
      : [...QUALITY, { value: h.awayKbps, label: `${(h.awayKbps / 1000).toFixed(1)} Mbps`, note: 'Set by hand' }],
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
            {#if p.bytes > 0}<span class={p.id} style:flex-grow={Math.max(p.bytes / all, 0.006)}></span>{/if}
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
    <h2 class="t-head">Room it may take</h2>
    <Item id="reel">
      <Stepper
        label="Live TV"
        note="For pausing and going back in what is on. The oldest goes first."
        value={h.reelGb}
        min={5}
        max={1000}
        step={h.reelGb >= 100 ? 50 : 5}
        words={(v) => `${v} GB`}
        onchange={(reelGb) => set({ reelGb })}
      />
      <div class="used">
        <Progress value={h.disk.reelBytes / (h.reelGb * GB)} label="Used by live TV" />
        <span class="t-small ink-2 num">{size(h.disk.reelBytes)} used</span>
      </div>
      <Stepper
        label="How far back it goes"
        value={h.reelHours}
        min={1}
        max={24}
        words={(v) => `${v} h`}
        onchange={(reelHours) => set({ reelHours })}
      />
    </Item>
    <Item id="films">
      <Stepper
        label="Movies and episodes"
        note="What was watched longest ago goes first."
        value={h.filmGb}
        min={10}
        max={5000}
        step={h.filmGb >= 500 ? 100 : h.filmGb >= 100 ? 50 : 10}
        words={(v) => `${v} GB`}
        onchange={(filmGb) => set({ filmGb })}
      />
      <div class="used">
        <Progress value={h.disk.filmBytes / (h.filmGb * GB)} label="Used by movies" />
        <span class="t-small ink-2 num">{size(h.disk.filmBytes)} used</span>
      </div>
    </Item>
    {#if wants > h.disk.freeBytes}
      <p class="t-label over" role="alert">
        That is {size(wants - h.disk.freeBytes)} more than the disk has left. Old things will go sooner than it says here.
      </p>
    {/if}
    <p class="t-body ink-2">
      Recordings stay until somebody deletes them, unless a number of days or a series says otherwise.
    </p>
  </section>

  <section>
    <h2 class="t-head">When nobody is watching</h2>
    <Item id="ahead">
      <Select
        label="Bring the next episode and the watchlist in ahead"
        value={h.fetchWhen ?? 'free'}
        options={[
          { value: 'free', label: 'Whenever the line is free', note: 'Stops the moment anybody wants it' },
          {
            value: 'hours',
            label: 'Only at certain hours',
            note: 'If a TV app shares the line and cannot be seen from here',
          },
          { value: 'never', label: 'Never' },
        ]}
        onchange={(fetchWhen) => set({ fetchWhen })}
      />
      {#if h.fetchWhen === 'free' && !sure}
        <p class="t-body ink-2">
          Until Tallylamp knows the TV app's login (under Connection), a TV could be kept waiting. So for now this
          happens only between {hour(h.fetchFrom)} and {hour(h.fetchTo)}.
        </p>
      {/if}
      {#if h.fetchWhen === 'hours' || (h.fetchWhen === 'free' && !sure)}
        <div class="hours">
          <Select label="From" value={h.fetchFrom ?? 1} options={hours} onchange={(fetchFrom) => set({ fetchFrom })} />
          <Select label="Until" value={h.fetchTo ?? 6} options={hours} onchange={(fetchTo) => set({ fetchTo })} />
        </div>
      {/if}
    </Item>
    <Item id="details">
      <Switch
        label="Learn more about movies and shows"
        note="Asks the provider what they are about and who is in them, one every few seconds, what you keep and what is new first. At night, unless nothing is ever brought in ahead, it also opens foreign ones for a moment, and listens and looks where a file names no language. Watching always comes first. How far it has come is under About."
        checked={h.details}
        onchange={(details) => set({ details })}
      />
      {#if h.details && h.ear}
        <p class="t-body ink-2">{h.ear}</p>
      {/if}
    </Item>
  </section>

  <section>
    <h2 class="t-head">Recordings</h2>
    <Item id="record-days">
      <Select
        label="Delete single recordings by themselves"
        value={h.recordDays ?? 0}
        options={keepFor(h.recordDays ?? 0)}
        onchange={(recordDays) => set({ recordDays })}
      />
      <p class="t-small ink-2">
        The days count from the recording, or from today for what is here already. Never a series, one marked to keep,
        or one somebody is in the middle of.
      </p>
    </Item>
    <Item id="padding">
      <Stepper
        label="Start early"
        value={h.padStart ?? 0}
        min={0}
        max={30}
        words={(v) => `${v} min`}
        onchange={(padStart) => set({ padStart })}
      />
      <Stepper
        label="Run over"
        note="Games often need 30 minutes or more"
        value={h.padStop ?? 0}
        min={0}
        max={120}
        step={5}
        words={(v) => `${v} min`}
        onchange={(padStop) => set({ padStop })}
      />
    </Item>
  </section>

  <section>
    <h2 class="t-head">Away from home</h2>
    <Item id="away">
      <Select
        label="Picture quality outside the house"
        value={h.awayKbps}
        options={quality}
        onchange={(awayKbps) => set({ awayKbps })}
      />
    </Item>
  </section>
{:else if house.answer.error}
  <p class="t-body">{house.answer.error.message}</p>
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
  .live {
    background: var(--ink-1);
  }
  .films {
    background: var(--ink-3);
  }
  .kept {
    background: var(--glass-4);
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
    margin-bottom: var(--s8);
  }
  .over {
    padding: var(--s12) var(--s16);
    border-radius: var(--round);
    background: var(--glass-1);
    box-shadow: inset 3px 0 var(--warn);
  }
  .hours {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 9rem));
    gap: var(--s12);
    margin-top: var(--s12);
  }
</style>
