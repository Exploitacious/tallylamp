<script lang="ts">
  import { ApiError, house, notices, session } from '../../lib/api';
  import { stillChoices } from '../../lib/format/choices';
  import { look } from '../../lib/look.svelte';
  import { push, type Told } from '../../lib/push.svelte';
  import { Button, Field, Row, Select, Skeleton, Switch } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { shows } from './facts.svelte';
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

  async function save(edit: { name?: string; trust?: string; first?: boolean }): Promise<boolean> {
    if (!me) return false;
    busy = true;
    try {
      house.screens = await later.saveScreen(me.id, edit);
      // Another setting saved leaves a name that is being typed.
      if (edit.name) {
        name = undefined;
        notices.say(`Device renamed to ${edit.name}.`, { kind: 'good' });
      }
      if (edit.trust) await session.refresh(); // a child's device puts an adult off it
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
  $effect(() => void push.look().catch(() => undefined)); // without an answer the switch is not there
  async function watchPrivately(on: boolean): Promise<boolean> {
    busy = true;
    try {
      await later.private(on);
      await session.refresh();
      house.screens = house.screens.map((s) => (s.this ? { ...s, private: on } : s));
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
  const WHAT =
    "Get reminders and stream availability alerts while Tallylamp is closed. Your browser's push service delivers them, encrypted so that only this browser can read them.";
  const TOLD: Record<Told, string> = {
    on: WHAT,
    off: WHAT,
    blocked: 'Notifications are blocked. Allow them for Tallylamp in your browser settings.',
    home: 'To get notifications on an iPhone or iPad, add Tallylamp to your Home Screen (tap Share, then Add to Home Screen) and open it from there.',
    no: 'This needs a browser that supports notifications, and an address that starts with https.',
    kid: '',
  };
  const way = (v: boolean | undefined) => (v === undefined ? 'auto' : v ? 'on' : 'off');
  const pick = (v: string) => (v === 'auto' ? undefined : v === 'on');
</script>

<section>
  <h2 class="t-head">Name and access</h2>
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
          oninput={(e) => {
            // Typed back to what it is: it follows the server again, also a name given on another device.
            const typed = e.currentTarget.value;
            name = typed === me?.name ? undefined : typed;
          }}
          label="Device name"
          maxlength={40}
          hint="Others see this name when you play something."
        />
        {#if name !== undefined && name.trim() && name.trim() !== me?.name}<Button kind="primary" type="submit" {busy}>
            Save
          </Button>{/if}
      </form>
    </Item>
    <Item id="trust">
      <Select
        label="Who uses this device?"
        value={me?.trust ?? 'shared'}
        options={trustOptions}
        save={(trust) => save({ trust })}
      />
    </Item>
    {#if shows('first')}
      <Item id="first">
        <Switch
          label={first.label}
          note={first.note}
          checked={!!me?.first}
          disabled={busy}
          save={(on) => save({ first: on })}
        />
      </Item>
    {/if}
  {:else}
    <Item id="name">
      <Row label="Device name" note="{me?.name ?? 'This device'}. An adult can rename it." />
    </Item>
  {/if}
</section>

{#if !push.state && push.lost}
  <section>
    <h2 class="t-head">Notifications</h2>
    <Unread
      title="Couldn't check notifications"
      why={push.lost.message}
      again={() => push.look().catch(() => undefined)}
    />
  </section>
{:else if !push.state}
  <Skeleton w="40%" />
{:else if shows('closed')}
  <section>
    <h2 class="t-head">Notifications</h2>
    <Item id="closed">
      <Switch
        label="Allow background notifications"
        note={TOLD[push.state]}
        checked={push.state === 'on'}
        disabled={push.state !== 'on' && push.state !== 'off'}
        save={(on) => (on ? push.turnOn() : push.turnOff())}
      />
    </Item>
  </section>
{/if}
{#if adult}
  <section>
    <h2 class="t-head">Playback on this device</h2>
    {#if shows('private')}
      <Item id="private">
        <Switch
          label="Private viewing"
          note="Saves no history, place, last channel or recommendations from what you watch here, until you turn it off. Others see that this device is playing, not what. Child profiles are never private."
          checked={!!(me?.private ?? session.screen?.private)}
          disabled={busy}
          save={watchPrivately}
        />
      </Item>
    {/if}
    <Item id="still-screen">
      <Select
        label="Inactivity timer on this device"
        note="Overrides each profile's timer here. Playback stops if nobody answers."
        value={look.still === undefined ? 'person' : String(look.still)}
        options={[{ value: 'person', label: 'Use profile setting' }, ...stillChoices]}
        onchange={(v) => look.setStill(v === 'person' ? undefined : Number(v))}
      />
    </Item>
  </section>
{/if}
{#if adult}<ScreenLocks />{/if}
<section>
  <h2 class="t-head">Display and performance</h2>
  <Item id="tv">
    <Select
      label="TV mode"
      note="Use larger text and navigate with the arrow and OK buttons on your remote. A narrow window keeps its usual layout."
      value={way(look.choice.tv)}
      options={[
        {
          value: 'auto',
          label: 'Automatic',
          note: look.choice.tv === undefined ? `Now ${look.remote ? 'on' : 'off'}.` : 'On for TV browsers.',
        },
        { value: 'on', label: 'On' },
        { value: 'off', label: 'Off' },
      ]}
      onchange={(v) => look.setTv(pick(v))}
    />
  </Item>
  <Item id="lean">
    <!-- What it is doing now is its own doing only while nobody has chosen. -->
    <Select
      label="Visual effects"
      note="Reduce shadows and animation if the app feels slow."
      value={way(look.choice.lean)}
      options={[
        {
          value: 'auto',
          label: 'Automatic',
          note: `Adjusts visual effects to suit this device.${look.choice.lean === undefined ? ` Now ${look.lean ? 'reduced' : 'full'}.` : ''}`,
        },
        { value: 'off', label: 'Full' },
        { value: 'on', label: 'Reduced', note: 'Faster on older TVs and tablets.' },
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
