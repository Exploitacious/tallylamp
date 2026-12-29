<script module lang="ts">
  /** "23:00" as a moment of today, for writing it the way this person reads a clock. */
  const LENGTHS = [15, 30, 45, 60, 90, 120, 180, 240];
  /** How long a time is, with what is set among them. */
  const lengths = (now: number) =>
    (LENGTHS.includes(now) ? LENGTHS : [...LENGTHS, now].sort((a, b) => a - b)).map((value) => ({
      value,
      label: duration(value),
    }));
  /** A time of day to be written out, on a day whose clock does not change. */
  function timeOfDay(at: string): number {
    const [h, m] = at.split(':').map(Number);
    return new Date(2026, 0, 1, h, m).getTime() / 1000;
  }
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { api, invalidate, notices, session, type Card } from '../lib/api';
  import { laterData } from '../lib/api/later';
  import type { SeriesFind, SeriesRule, SeriesShow, SeriesShowing, SeriesTry } from '../lib/api/types';
  import { clock } from '../lib/clock.svelte';
  import { mustSays } from '../lib/format/choices';
  import { atClock } from '../lib/format/before';
  import { clockTime, duration, hourTime, when } from '../lib/format/time';
  import { ask } from '../lib/series/ask';
  import { keepChoices, keepOf, keepValue, namesOf, NIGHTS, nightName, proper } from '../lib/series/shelf';
  import {
    Button,
    Chips,
    Field,
    Icon,
    Pending,
    Plate,
    Select,
    Sheet,
    Skeleton,
    Stepper,
    Switch,
    TimeField,
  } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';
  import { router } from '../router';
  import type { Seed } from './open';

  /**
   * A show to record again and again, whether or not it is on today: its name, where, which nights and about when. What it would do
   * is said under the form while somebody is still choosing.
   */
  let { seed, onclose }: { seed: Seed; onclose: () => void } = $props();
  const begin = untrack(() => {
    const r = seed.series?.rule;
    const at = seed.start ? new Date(seed.start * 1000) : undefined;
    const two = (n: number) => String(n).padStart(2, '0');
    return {
      title: r?.title ?? seed.title ?? '',
      channel: seed.series?.card ?? (seed.channel as Card | undefined),
      nights: r?.nights ?? [],
      at: r?.at ?? (at ? `${two(at.getHours())}:${two(at.getMinutes())}` : ''),
      names: r?.names?.join(', ') ?? '',
      // Without days the server keeps no "either": adding days then reads as the hint promises.
      either: r?.nights?.length ? !!r.either : true,
      fresh: !r?.every,
      keep: keepValue(r?.keep, r?.keepN),
      must: !!r?.must,
      before: r?.padStart,
      after: r?.padStop,
      clock: !!(r?.minutes ?? seed.clock),
      minutes: r?.minutes ?? 30,
    };
  });

  let open = $state(true);
  let title = $state(begin.title);
  let channel = $state.raw(begin.channel);
  let nights = $state(begin.nights);
  let at = $state(begin.at);
  let names = $state(begin.names);
  let either = $state(begin.either);
  let fresh = $state(begin.fresh);
  let keep = $state(begin.keep);
  let must = $state(begin.must);
  let before = $state(begin.before);
  let after = $state(begin.after);
  let more = $state(untrack(() => !!seed.series && must));
  /** Whom the guide has to name is a main thing once somebody was named, and one of many before. It does not move while they type. */
  let named = $state(begin.names !== '');
  let where = $state('');
  let busy = $state(false);
  /** By the clock: an hour of the chosen nights, whatever is on. */
  let clocked = $state(begin.clock);
  let minutes = $state(begin.minutes);

  const h24 = $derived(session.prefs.clock24);
  /** Where a day of television ends (internal/keep/rule.go), as this person's clock writes it. */
  const fiveAM = $derived(hourTime(new Date(2026, 0, 1, 5).getTime() / 1000, h24));
  const now = $derived(clock.minute);
  const editing = $derived(seed.series?.id);

  /** Counted up by "Try again": everything that is asked here is asked once more. */
  let tries = $state(0);
  /** Asks a little after the last change, and forgets the answer to a question that has changed. */
  function later<T>(
    wait: number,
    make: () => ((signal: AbortSignal) => Promise<T>) | undefined,
    got: (v: T | undefined, err?: Error) => void,
  ) {
    $effect(() => {
      void tries;
      const run = make();
      if (!run) return got(undefined);
      const stop = new AbortController();
      const t = setTimeout(
        () =>
          run(stop.signal).then(
            (v) => !stop.signal.aborted && got(v),
            (err: Error) => !stop.signal.aborted && got(undefined, err),
          ),
        wait,
      );
      return () => (clearTimeout(t), stop.abort());
    });
  }

  // ---- the name, and where it is on ----
  let found = $state.raw<SeriesFind>();
  let unfound = $state('');
  const finding = $derived(!clocked && title.trim().length > 1 && !channel);
  later(
    180,
    () => (finding ? (signal) => ask.find(title.trim(), { signal }) : undefined),
    (v, err) => ((found = v), (unfound = err?.message ?? '')),
  );
  let channels = $state.raw<Card[]>();
  let unsearched = $state('');
  const searching = $derived(where.trim().length > 1 && !channel);
  later(
    180,
    () => (searching ? (signal) => api.search(where.trim(), false, { signal }) : undefined),
    (v, err) => {
      unsearched = err?.message ?? '';
      const list = v?.groups.find((g) => g.id === 'channels')?.cards ?? [];
      const top = v?.top?.kind === 'channel' ? v.top : undefined;
      channels = v && (top ? [top, ...list.filter((c) => c.key !== top.key)] : list).slice(0, 5);
    },
  );
  /** "Daily Show with John Stewart" is a show and a wish. */
  function apart() {
    if (!found?.names?.length || names || !title.toLowerCase().includes(found.names[0]!.toLowerCase())) return;
    names = proper(found.names.join(', '));
    title = found.title;
    named = true;
  }
  function choose(s: SeriesShow) {
    apart();
    title = s.title;
    channel = s.channel;
    at ||= s.at ?? '';
  }
  function chooseChannel(c: Card) {
    apart();
    if (!clocked) title = proper(title);
    channel = c;
  }

  // ---- what it would do ----
  /** The time in the field, by this person's clock: the browser writes its field by its own language. */
  const chosen = $derived(at ? clockTime(timeOfDay(at), h24) : '');
  const rule = $derived<SeriesRule | undefined>(
    channel && (clocked ? at : title.trim())
      ? {
          // By the clock and without a name it is called after its channel.
          title: title.trim() || channel.title,
          channel: channel.key,
          nights,
          at,
          ...(clocked ? { minutes } : {}),
          every: !fresh && !clocked,
          names: clocked ? [] : namesOf(names),
          either: !clocked && either && nights.length > 0,
          must,
          ...(before === undefined ? {} : { padStart: before }),
          ...(after === undefined ? {} : { padStop: after }),
          ...keepOf(keep),
        }
      : undefined,
  );
  /** The rule as the form began with it: saving sends what differs from this. */
  const first = untrack(() => rule);
  interface Answer {
    of: SeriesRule;
    would?: SeriesTry;
    wrong?: string;
  }
  let answered = $state.raw<Answer>();
  /** The household's times, as the last answer had them: the same whatever is chosen. */
  let usually = $state.raw<SeriesRule>();
  later<Answer>(
    220,
    () => {
      const r = rule;
      return (
        r &&
        ((signal) =>
          ask.try(r, { signal }).then(
            (would) => ({ of: r, would }),
            (err: Error) => ({ of: r, wrong: err.message }),
          ))
      );
    },
    (v) => {
      if (!v) return;
      answered = v;
      if (v.would) usually = v.would.rule;
    },
  );
  // Beside another choice than the one it answers, an answer is not shown.
  const would = $derived(answered?.of === rule ? answered?.would : undefined);
  const wrong = $derived(answered?.of === rule ? answered?.wrong : undefined);
  const exists = $derived(would?.exists && would.exists !== editing ? would.exists : undefined);
  const day = (s: SeriesShowing) => when(s.start, now, h24);
  const coming = $derived(would?.coming.slice(0, 3) ?? []);
  const leftOut = $derived(would?.leftOut.slice(0, 2) ?? []);

  const pending = new Pending();
  function save(e: SubmitEvent) {
    e.preventDefault();
    if (!rule || busy || exists) return;
    // Nothing was changed: nothing is written.
    if (editing !== undefined && JSON.stringify(rule) === JSON.stringify(first)) return void (open = false);
    void pending.track(send(rule));
  }
  async function send(rule: SeriesRule): Promise<boolean> {
    busy = true;
    let taken = false;
    try {
      const s = editing ? await ask.change(editing, rule, first!) : await ask.add(rule);
      laterData.series().patch((all) => [...all.filter((x) => x.id !== s.id), s]);
      invalidate('recordings', 'series', 'library', 'program');
      open = false;
      // The rule, what there is of it on the schedule, and what of that has no room.
      notices.say([s.say, s.wait, s.warn].filter(Boolean).join(' '), {
        kind: s.warn ? 'warn' : 'good',
        stay: s.warn || s.wait ? 12_000 : undefined,
      });
      if (editing === undefined && router.match?.name === 'library') router.query({ show: `${s.id}` });
      taken = true;
    } catch (err) {
      notices.fail(err);
    }
    busy = false;
    return taken;
  }
  const toggle = (v: string) => {
    if (v === '') nights = [];
    else nights = nights.includes(+v) ? nights.filter((n) => n !== +v) : [...nights, +v].sort();
    if (nights.length === 7) nights = [];
  };
</script>

{#snippet who()}
  <Field
    label="Keywords in the listing"
    bind:value={names}
    placeholder="A host or a team"
    maxlength={300}
    autocomplete="off"
    hint={names && !nights.length
      ? 'Guides may leave names out. Also choose days, and either one will match.'
      : undefined}
  />
  {#if names.trim() && nights.length}
    <Chips
      label="Match rules"
      wrap
      value={either ? 'either' : 'both'}
      chips={[
        { value: 'either', label: 'Day or keyword' },
        { value: 'both', label: 'Day and keyword' },
      ]}
      onchange={(v) => (either = v === 'either')}
    />
  {/if}
{/snippet}

<Sheet
  bind:open
  title={editing ? 'Edit recording' : clocked ? 'Set a weekly schedule' : 'Record a series'}
  size="m"
  settle={pending.settle}
  {onclose}
>
  <form id="series" onsubmit={save}>
    {#if !editing}
      <Chips
        label="What to record"
        wrap
        value={clocked ? 'clock' : 'show'}
        chips={[
          { value: 'show', label: 'Series' },
          { value: 'clock', label: 'By day and time' },
        ]}
        onchange={(v) => (clocked = v === 'clock')}
      />
    {/if}
    <!-- Said before anything is entered: every day is chosen from the start, and there is no date to give. -->
    {#if clocked}<p class="t-body ink-2">Record at the same time every week on the days you choose.</p>{/if}
    <Field
      label={clocked ? 'Name' : 'Show title'}
      bind:value={title}
      placeholder={clocked ? (channel?.title ?? 'Optional') : 'Show title'}
      maxlength={200}
      autocomplete="off"
      clear
      data-autofocus={title || clocked ? undefined : ''}
      required={!clocked}
    />
    {#if channel}
      <div class="on">
        <Plate name={channel.title} logo={channel.logo} plate={channel.plate} hue={channel.hue} width={4} />
        <span class="what">
          <span class="t-small ink-2">Channel</span><span class="t-label cut">{channel.title}</span>
        </span>
        <Button size="s" kind="quiet" onclick={() => ((channel = undefined), (where = ''))}>Change channel</Button>
      </div>

      <fieldset>
        <legend class="t-label">Days</legend>
        <Chips
          label="Days"
          wrap
          value={nights.length ? nights.map(String) : ['']}
          chips={[{ value: '', label: 'Every day' }, ...NIGHTS.map((n) => ({ value: `${n}`, label: nightName(n) }))]}
          onchange={toggle}
        />
      </fieldset>
      <div class="two">
        {#if clocked}
          <TimeField
            label="Start time"
            bind:value={at}
            {h24}
            hint={at
              ? `Starts at ${chosen}.${at < '05:00' ? ` Times before ${fiveAM} count toward the previous day.` : ''}`
              : undefined}
          />
          <Select label="Duration" bind:value={minutes} options={lengths(minutes)} />
        {:else}
          <TimeField
            label="Approximate start time"
            bind:value={at}
            {h24}
            empty="Any time"
            hint={at
              ? `Includes airings up to 1 hour before or 90 minutes after ${chosen}.`
              : 'Leave empty for any time.'}
          />
        {/if}
        <Select label="Keep episodes" bind:value={keep} options={keepChoices(keep)} />
      </div>
      {#if !clocked}
        <Switch
          bind:checked={fresh}
          label="New episodes only"
          note="Reruns may be included if the guide doesn't identify them."
        />
        {#if named}{@render who()}{/if}
      {/if}

      <section class="would" aria-live="polite">
        {#if exists}
          <p class="t-label">
            {clocked && would?.rule.title === channel.title
              ? `${channel.title} is already set to record at that time.`
              : `${would?.rule.title} on ${channel.title} is already set to record.`}
          </p>
        {:else if wrong}
          <Unread title="Couldn't check what would be recorded" why={wrong} again={() => tries++} />
        {:else if would}
          <p class="t-label say">{would.say}</p>
          {#if coming.length}
            <ul class="t-small num">
              {#each coming as s (s.start)}
                <li>
                  {day(s)}{#if s.sub}<span class="ink-2">, {s.sub}</span>{/if}
                </li>
              {/each}
            </ul>
          {:else if would.wait}<p class="t-small ink-2">{would.wait}</p>{/if}
          {#each leftOut as s (s.start)}
            <p class="t-small ink-2 num">Not {atClock(day(s))}: {s.why}.</p>
          {/each}
        {:else}<Skeleton w="70%" />{/if}
      </section>

      {#if more}
        {#if !named && !clocked}{@render who()}{/if}
        <!-- The household's times, once the server has said them: a number of the form's own would be saved by one press. -->
        {#if before !== undefined || usually}
          <Stepper
            label="Start early"
            value={before ?? usually?.padStart ?? 0}
            min={0}
            max={30}
            words={(n) => (n ? duration(n) : 'None')}
            onchange={(n) => (before = n)}
          />
          <Stepper
            label="End late"
            note="Late-night programs often run long."
            value={after ?? usually?.padStop ?? 0}
            min={0}
            max={90}
            step={5}
            words={(n) => (n ? duration(n) : 'None')}
            onchange={(n) => (after = n)}
          />
        {/if}
        <Switch bind:checked={must} label="Record even if someone is watching" note={mustSays} />
      {:else}
        <button type="button" class="more t-label" onclick={() => (more = true)}>
          <Icon name="down" size={1.125} />More options
        </button>
      {/if}
    {:else}
      {#if finding && !found}
        {#if unfound}<Unread title="Couldn't search the listings" why={unfound} again={() => tries++} />
        {:else}<Skeleton w="60%" />{/if}
      {/if}
      {#if !clocked && found?.shows.length}
        <div class="list" data-nav="list">
          {#each found.shows as s (`${s.channel.key}/${s.title}`)}
            <button type="button" class="hit" onclick={() => choose(s)}>
              <Plate
                name={s.channel.title}
                logo={s.channel.logo}
                plate={s.channel.plate}
                hue={s.channel.hue}
                width={4}
              />
              <span class="what">
                <span class="t-label cut">{s.title}</span>
                <span class="t-small ink-2 cut num">
                  {s.channel.title}{s.at ? `, about ${clockTime(timeOfDay(s.at), h24)}` : ''}{s.series
                    ? '. Already set to record'
                    : ''}
                </span>
              </span>
            </button>
          {/each}
        </div>
      {/if}
      {#if clocked || title.trim().length > 1}
        <Field
          label={clocked
            ? 'Channel'
            : found && !found.shows.length
              ? 'No listings found. Choose a channel.'
              : 'Or choose a channel'}
          bind:value={where}
          icon="search"
          placeholder="Search channels"
          autocomplete="off"
        />
        {#if searching && !channels}
          {#if unsearched}<Unread title="Couldn't search the channels" why={unsearched} again={() => tries++} />
          {:else}<Skeleton w="50%" />{/if}
        {/if}
        <div class="list" data-nav="list">
          {#each channels ?? [] as c (c.key)}
            <button type="button" class="hit" onclick={() => chooseChannel(c)}>
              <Plate name={c.title} logo={c.logo} plate={c.plate} hue={c.hue} width={4} />
              <span class="what">
                <span class="t-label cut">{c.title}</span>
                {#if c.sub}<span class="t-small ink-2 cut">{c.sub}</span>{/if}
              </span>
            </button>
          {/each}
        </div>
      {/if}
    {/if}
  </form>
  {#snippet actions()}
    <Button onclick={() => (open = false)}>Cancel</Button>
    {#if exists}
      <Button
        kind="primary"
        onclick={() => {
          open = false;
          router.go(router.href('library', { tab: 'recordings' }, { show: `${exists}` }));
        }}
      >
        Open
      </Button>
    {:else}
      <Button kind="primary" type="submit" form="series" disabled={!rule || !!wrong} {busy}>
        {editing ? 'Save' : clocked ? 'Save schedule' : 'Record series'}
      </Button>
    {/if}
  {/snippet}
</Sheet>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  fieldset {
    display: grid;
    gap: var(--s8);
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  legend {
    padding: 0;
    margin-bottom: var(--s8);
  }
  .on,
  .hit {
    display: flex;
    align-items: center;
    gap: var(--s12);
    width: 100%;
    text-align: left;
  }
  .hit {
    padding: var(--s8);
    border-radius: var(--round);
  }
  @media (hover: hover) {
    .hit:hover {
      background: var(--glass-2);
    }
  }
  .list {
    display: grid;
    margin: calc(-1 * var(--s8));
  }
  .what {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  /* The chosen channel's name is read whole: its button goes below where the sheet has not the width for both. */
  .on {
    flex-wrap: wrap;
  }
  .on > .what {
    flex-basis: 10rem;
  }
  .on .cut {
    white-space: normal;
    overflow-wrap: break-word;
  }
  /* Large text on a phone: the logos give way to the names. */
  @media (max-width: 18rem) {
    .on > :global(.plate),
    .hit > :global(.plate) {
      display: none;
    }
    .what > .cut {
      white-space: normal;
      overflow-wrap: break-word;
    }
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
    gap: var(--s16);
    align-items: start;
  }
  /* A choice beside a field is laid out like one: a settings row's own air would set its name lower than the name next to it. */
  .two > :global(.setting) {
    min-height: 0;
    padding-block: 0;
  }
  .more {
    display: flex;
    align-items: center;
    gap: var(--s8);
    justify-self: start;
    min-height: 2.75rem;
    color: var(--ink-2);
  }
  .would {
    display: grid;
    gap: var(--s4);
    padding: var(--s16);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  .would ul {
    display: grid;
    gap: 0.125rem;
  }
</style>
