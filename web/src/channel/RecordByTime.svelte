<script lang="ts">
  import { clock } from '../lib/clock.svelte';
  import { clockTime, dayName, span } from '../lib/format/time';
  import { daysOn, floorHalf, HALF, midnight, timeOn } from '../lib/guide/axis';
  import { programs, type On } from '../lib/guide/programs.svelte';
  import { session } from '../lib/api';
  import { Button, Field, Pending, Select, Sheet, TimeField } from '../lib/ui';

  /** For when the guide says nothing, or says it wrong: a day and two times. */
  interface Props {
    open: boolean;
    on: On;
  }
  let { open = $bindable(), on }: Props = $props();

  /** The day's midnight, not how far off it is: the chosen day stays when midnight passes under the sheet. */
  let day = $state('');
  let from = $state('');
  let to = $state('');
  let title = $state('');
  let busy = $state(false);
  const two = (n: number) => String(n).padStart(2, '0');
  const field = (t: number) => {
    const d = new Date(t * 1000);
    return `${two(d.getHours())}:${two(d.getMinutes())}`;
  };
  $effect(() => {
    if (!open) return;
    const next = floorHalf(clock.now()) + HALF;
    day = String(midnight(next));
    from = field(next);
    to = field(next + 2 * HALF);
    title = '';
  });

  const now = $derived(clock.minute);
  // The chosen day stays on offer once it is yesterday: a span that runs past midnight may still be on.
  const days = $derived(
    [
      ...(day && Number(day) < midnight(now) ? [Number(day)] : []),
      ...Array.from({ length: 8 }, (_, i) => daysOn(midnight(now), i)),
    ].map((t) => ({ value: String(t), label: dayName(t, now) })),
  );
  const at = (time: string, on: number) => {
    const m = /^(\d\d):(\d\d)/.exec(time);
    return m ? timeOn(on, Number(m[1]), Number(m[2])) : NaN;
  };
  const start = $derived(at(from, Number(day)));
  // An end before the start is the next morning.
  const stop = $derived.by(() => {
    const t = at(to, Number(day));
    return t <= start ? daysOn(t, 1) : t;
  });
  const wrong = $derived(
    Number.isNaN(start) || Number.isNaN(stop)
      ? 'Enter a start time and an end time.'
      : stop <= now
        ? 'That time has already passed.'
        : stop - start > 12 * 3600
          ? 'A recording can be 12 hours at most.'
          : '',
  );

  // The browser writes its time fields by its own language, AM and PM or not. So the sheet says the two times back
  // by this person's clock, also beside what is wrong with them.
  const h24 = $derived(session.prefs.clock24);
  const chosen = $derived(
    Number.isNaN(start) || Number.isNaN(stop) ? '' : `${clockTime(start, h24)} to ${clockTime(stop, h24)}`,
  );
  const said = $derived(
    wrong
      ? [chosen && `${chosen}.`, wrong].filter(Boolean).join(' ')
      : `${chosen}, ${span(stop - start)}${midnight(stop) !== midnight(start) ? ', ends the next day' : ''}.`,
  );

  const pending = new Pending();
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (wrong || busy) return;
    busy = true;
    // Unnamed it goes by its channel: every place that shows it has its hours beside it, also once they are changed.
    const name = title.trim() || on.name;
    const done = await pending.track(programs().record(on, { s: start, e: stop, t: name }));
    busy = false;
    if (done) open = false; // else the day, the times and the name stay as they were typed
  }
</script>

<Sheet bind:open title="Schedule a recording" size="s" settle={pending.settle}>
  <form id="by-time" onsubmit={save}>
    <Select label="Day" bind:value={day} options={days} />
    <div class="times">
      <TimeField label="Start time" bind:value={from} {h24} required />
      <TimeField label="End time" bind:value={to} {h24} required />
    </div>
    <Field label="Name" bind:value={title} placeholder={on.name} maxlength={120} />
    <p class={['t-small', wrong ? 'wrong' : 'ink-2']} role="status">
      {said}
    </p>
  </form>
  {#snippet actions()}
    <Button onclick={() => (open = false)}>Cancel</Button>
    <Button kind="primary" icon="record" type="submit" form="by-time" disabled={!!wrong} {busy}>Record</Button>
  {/snippet}
</Sheet>

<style>
  form {
    display: grid;
    gap: var(--s16);
  }
  .times {
    display: grid;
    grid-template-columns: repeat(
      auto-fit,
      minmax(min(100%, 7.5rem), 1fr)
    ); /* a time and its button, at any text size */
    gap: var(--s12);
  }
  .wrong::before {
    content: '';
    display: inline-block;
    width: 0.5em;
    height: 0.5em;
    margin-right: 0.5em;
    background: var(--warn);
  }
</style>
