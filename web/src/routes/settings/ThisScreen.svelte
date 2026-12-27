<script lang="ts">
  import { ApiError, house, notices, session } from '../../lib/api';
  import { stillChoices } from '../../lib/format/choices';
  import { look } from '../../lib/look.svelte';
  import { push, type Told } from '../../lib/push.svelte';
  import { Button, Field, Select, Switch } from '../../lib/ui';
  import Item from './Item.svelte';
  import ScreenLocks from './ScreenLocks.svelte';
  import { first, trustOptions } from './trust';
  import { later } from '../../lib/api/later';

  /** What belongs to this browser, whoever is looking at it. */
  const adult = $derived(!session.kid);
  const me = $derived(house.screens.find((s) => s.this) ?? session.screen);
  let name = $state<string>();
  const shown = $derived(name ?? me?.name ?? '');
  let busy = $state(false);

  async function save(edit: { name?: string; trust?: string; first?: boolean }) {
    if (!me) return;
    busy = true;
    try {
      house.screens = await later.saveScreen(me.id, edit);
      name = undefined;
      if (edit.name) notices.say(`This screen is called ${edit.name} now.`, { kind: 'good' });
      if (edit.trust) await session.refresh(); // a kid's screen puts an adult off it
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  $effect(() => void push.look().catch(() => undefined)); // without an answer the switch is not there
  async function watchPrivately(on: boolean) {
    busy = true;
    try {
      await later.private(on);
      await session.refresh();
      house.screens = house.screens.map((s) => (s.this ? { ...s, private: on } : s));
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  const TOLD: Record<Told, string> = {
    on: 'Reminders and "Tell me when it is free" also arrive when Tallylamp is closed. They go through the push service of whoever makes this browser, locked so that only this browser can read them.',
    off: 'Reminders and "Tell me when it is free" also arrive when Tallylamp is closed. They go through the push service of whoever makes this browser, locked so that only this browser can read them.',
    blocked:
      'This browser was told to refuse notifications from Tallylamp. That is changed in the settings of the browser.',
    home: 'On an iPhone or iPad this works once Tallylamp is on the Home Screen: Share, then Add to Home Screen, and open it from there.',
    no: 'This needs a browser that can show notifications, and an address that begins with https.',
    kid: '',
  };
  const way = (v: boolean | undefined) => (v === undefined ? 'auto' : v ? 'on' : 'off');
  const pick = (v: string) => (v === 'auto' ? undefined : v === 'on');
</script>

<section>
  <h2 class="t-head">Its place in the house</h2>
  {#if adult}
    <Item id="name">
      <form
        onsubmit={(e) => {
          e.preventDefault();
          if (name?.trim() && name.trim() !== me?.name) void save({ name: name.trim() });
        }}
      >
        <Field
          value={shown}
          oninput={(e) => (name = e.currentTarget.value)}
          label="Name"
          maxlength={40}
          hint="The others see it when something plays here."
        />
        {#if name !== undefined && name.trim() && name.trim() !== me?.name}<Button kind="primary" type="submit" {busy}>
            Save
          </Button>{/if}
      </form>
    </Item>
    <Item id="trust" also={me?.trust === 'kid' ? 'first private' : ''}>
      <Select
        label="Whose it is"
        value={me?.trust ?? 'shared'}
        options={trustOptions}
        onchange={(trust) => void save({ trust })}
      />
    </Item>
    {#if me?.trust !== 'kid'}
      <Item id="first">
        <Switch
          label={first.label}
          note={first.note}
          checked={!!me?.first}
          disabled={busy}
          onchange={(on) => void save({ first: on })}
        />
      </Item>
    {/if}
  {:else}
    <Item id="name"><p class="t-body">This is {me?.name ?? 'a screen'}. A grown-up can rename it.</p></Item>
  {/if}
</section>

{#if adult && push.state && push.state !== 'kid'}
  <section>
    <h2 class="t-head">When it is closed</h2>
    <Item id="closed">
      <Switch
        label="Tell this screen things when Tallylamp is closed"
        note={TOLD[push.state]}
        checked={push.state === 'on'}
        disabled={push.state !== 'on' && push.state !== 'off'}
        onchange={(on) => void (on ? push.turnOn() : push.turnOff())}
      />
    </Item>
  </section>
{/if}
{#if adult}
  <section>
    <h2 class="t-head">Playing here</h2>
    {#if me?.trust !== 'kid'}
      <Item id="private">
        <Switch
          label="Watch privately"
          note="Until this is turned off, nothing watched on this screen is written down: no place to go on from, no history, no last channel, nothing for the picks. Others read that something is on, not what. A kid who is picked here is not private."
          checked={!!(me?.private ?? session.screen?.private)}
          disabled={busy}
          onchange={(on) => void watchPrivately(on)}
        />
      </Item>
    {/if}
    <Item id="still-screen">
      <Select
        label="Still watching? on this screen"
        value={look.still === undefined ? 'person' : String(look.still)}
        options={[{ value: 'person', label: 'As each person chose' }, ...stillChoices]}
        onchange={(v) => look.setStill(v === 'person' ? undefined : Number(v))}
      />
    </Item>
  </section>
{/if}
{#if adult}<ScreenLocks />{/if}
<section>
  <h2 class="t-head">How it draws</h2>
  <Item id="tv">
    <Select
      label="TV mode"
      value={way(look.choice.tv)}
      options={[
        {
          value: 'auto',
          label: 'Decide by itself',
          note: look.choice.tv === undefined ? `Now ${look.tv ? 'on' : 'off'}` : '',
        },
        { value: 'on', label: 'On', note: 'Large type, everything by arrows and OK' },
        { value: 'off', label: 'Off' },
      ]}
      onchange={(v) => look.setTv(pick(v))}
    />
  </Item>
  <Item id="lean">
    <Select
      label="Shadows and movement"
      value={way(look.choice.lean)}
      options={[
        {
          value: 'auto',
          label: 'Decide by itself',
          note: look.lean ? 'Now drawing less, because this screen is slow' : 'Now drawing everything',
        },
        { value: 'off', label: 'Draw everything' },
        { value: 'on', label: 'Draw less', note: 'Quicker on old TVs and tablets' },
      ]}
      onchange={(v) => look.setLean(pick(v))}
    />
  </Item>
</section>

<style>
  form {
    display: flex;
    align-items: flex-start;
    gap: var(--s8);
  }
  form > :global(.field) {
    flex: 1;
  }
  form > :global(.button) {
    margin-top: calc(var(--t-label-l) + 0.375rem);
  }
</style>
