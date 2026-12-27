<script lang="ts">
  import { ApiError, house, notices, type DeviceName, type Screen } from '../../lib/api';
  import { signOut } from '../../lib/api/acts';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { houseSettings } from '../../lib/house/settings.svelte';
  import { Button, EmptyState, Field, Icon, IconButton, menu, type IconName } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';
  import Logs from './Logs.svelte';
  import Password from './Password.svelte';
  import { first, trustName, trustOptions } from './trust';
  import { later } from '../../lib/api/later';

  /** Every browser that is signed in, and what to call the TV apps that share the line. */
  const KIND: Record<string, IconName> = { tv: 'tv', phone: 'phone', tablet: 'tablet', desktop: 'desktop' };
  const list = $derived(
    [...house.screens].sort((a, b) => Number(!!b.this) - Number(!!a.this) || (b.lastSeen ?? 0) - (a.lastSeen ?? 0)),
  );
  const seen = (s: Screen) =>
    s.this
      ? 'This one'
      : s.online
        ? 'Open now'
        : s.lastSeen
          ? `Last seen ${midway(ago(s.lastSeen, clock.minute))}`
          : 'Not seen yet';

  let renaming = $state<string>();
  let name = $state('');
  let out = $state<string>();
  /** False when the server did not take it, which has been said: then nothing is closed and nothing is called done. */
  async function run(work: () => Promise<Screen[]>): Promise<boolean> {
    try {
      house.screens = await work();
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    }
  }
  function more(s: Screen, at: Element) {
    menu.open(
      [
        ...trustOptions.map((o) => ({
          label: o.label,
          note: o.note,
          checked: (s.trust ?? 'shared') === o.value,
          run: () => void run(() => later.saveScreen(s.id, { trust: o.value })),
        })),
        null,
        s.trust !== 'kid' && {
          ...first,
          checked: !!s.first,
          run: () => void run(() => later.saveScreen(s.id, { first: !s.first })),
        },
        {
          label: 'Rename',
          run: () => {
            renaming = s.id;
            name = s.name;
          },
        },
        { label: s.this ? 'Sign this one out' : 'Sign it out', run: () => (out = s.id) },
      ],
      { at, title: s.name },
    );
  }
  async function remove(s: Screen) {
    out = undefined;
    if (s.this) return void signOut();
    if (await run(() => later.removeScreen(s.id))) notices.say(`${s.name} is signed out.`);
  }

  // TV apps: only an address and the name we gave it. Nothing else is known about them.
  let names = $state.raw<DeviceName[]>();
  const apps = $derived(names ?? houseSettings.now?.names ?? []);
  const changed = $derived(!!names);
  const setName = (i: number, v: string) => (names = apps.map((d, k) => (k === i ? { ...d, name: v } : d)));
  async function saveNames() {
    if (names && (await houseSettings.set({ names: names.map((d) => ({ ...d, name: d.name.trim() })) })))
      names = undefined;
  }
</script>

<section>
  <Item id="screens">
    <ul data-nav="list">
      {#each list as s (s.id)}
        <li>
          <span class={['ink-2', { off: !s.online && !s.this }]}>
            <Icon name={KIND[s.kind] ?? 'desktop'} size={1.5} />
          </span>
          {#if renaming === s.id}
            <form
              onsubmit={(e) => {
                e.preventDefault();
                if (name.trim())
                  void run(() => later.saveScreen(s.id, { name: name.trim() })).then((ok) => {
                    if (ok) renaming = undefined;
                  });
              }}
            >
              <Field bind:value={name} label="Name" quiet maxlength={40} autofocus />
              <Button kind="primary" type="submit" disabled={!name.trim()}>Save</Button>
              <Button kind="quiet" onclick={() => (renaming = undefined)}>Cancel</Button>
            </form>
          {:else if out === s.id}
            <span class="words">
              <span class="t-label">Sign {s.name} out?</span>
              <span class="t-small ink-2">It needs the house password or a code to come back.</span>
            </span>
            <Button size="s" onclick={() => void remove(s)}>Sign it out</Button>
            <Button size="s" kind="quiet" onclick={() => (out = undefined)}>Keep it</Button>
          {:else}
            <span class="words">
              <span class="t-label cut">{s.name}</span>
              <span class="t-small ink-2 num">
                {seen(s)}, {trustName(s.trust).toLowerCase()}{s.first ? ', always comes first' : ''}
              </span>
            </span>
            <IconButton icon="more" label="More for {s.name}" onclick={(e) => more(s, e.currentTarget)} />
          {/if}
        </li>
      {/each}
    </ul>
  </Item>
  <Item
    id="password"
    title="House password"
    note="It lets a new screen in. A forgotten one is replaced on the server: see Install in the docs."
  >
    <Password />
  </Item>
  <Item
    id="pair"
    title="Let a new screen in"
    note="Open Tallylamp on it. It shows a code, or asks for the house password."
  >
    <div><Button icon="plus" href={router.href('pair')}>Type its code</Button></div>
  </Item>
</section>

<section>
  <h2 class="t-head">For trouble</h2>
  <Item
    id="logs"
    title="Logs from screens"
    note="Addresses and passwords are taken out as they arrive. They stay here for a month and are sent nowhere."
  >
    <Logs />
  </Item>
</section>

<section>
  <h2 class="t-head">TV apps on the same line</h2>
  <Item id="apps">
    {#if apps.length}
      <form
        class="apps"
        onsubmit={(e) => {
          e.preventDefault();
          void saveNames();
        }}
      >
        <p class="t-body ink-2">
          Apps that play straight from the server have no name of their own, only an address. What you type here is what
          everybody reads: "Living room TV is watching".
        </p>
        {#each apps as d, i (d.addr)}
          <Field
            value={d.name}
            oninput={(e) => setName(i, e.currentTarget.value)}
            label={d.addr}
            placeholder="Living room TV"
            maxlength={40}
            hint={d.seen ? `Last on the line ${midway(ago(d.seen, clock.minute))}` : undefined}
          />
        {/each}
        {#if changed}<div>
            <Button kind="primary" type="submit" busy={houseSettings.saving}>Save the names</Button>
          </div>{/if}
      </form>
    {:else}
      <EmptyState
        small
        title="No TV app has used the line yet"
        say="When one does, it shows up here and you can name it."
      />
    {/if}
  </Item>
</section>

<style>
  li {
    display: flex;
    align-items: center;
    gap: var(--s16);
    min-height: 3.5rem;
  }
  .off {
    opacity: 0.5;
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  form {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--s8);
  }
  form > :global(.field) {
    flex: 1;
  }
  .apps {
    display: grid;
    gap: var(--s16);
  }
</style>
