<script lang="ts">
  import { ApiError, api, data, house, notices, type Screen } from '../../lib/api';
  import { signOut } from '../../lib/api/acts';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { houseSettings } from '../../lib/house/settings.svelte';
  import {
    Button,
    EmptyState,
    Field,
    Icon,
    IconButton,
    menu,
    Skeleton,
    type IconName,
    type MenuItems,
  } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';
  import Logs from './Logs.svelte';
  import Password from './Password.svelte';
  import { first, trustName, trustOptions } from './trust';
  import Unread from '../../lib/ui/Unread.svelte';
  import { later } from '../../lib/api/later';

  /** Every device that is signed in, and what to call the TV apps that share the provider connection. */
  const KIND: Record<string, IconName> = { tv: 'tv', phone: 'phone', tablet: 'tablet', desktop: 'desktop' };
  const list = $derived(
    [...house.screens].sort((a, b) => Number(!!b.this) - Number(!!a.this) || (b.lastSeen ?? 0) - (a.lastSeen ?? 0)),
  );
  const seen = (s: Screen) =>
    s.this
      ? 'This device'
      : s.online
        ? 'Online'
        : s.lastSeen
          ? `Last seen ${midway(ago(s.lastSeen, clock.minute))}`
          : 'No activity yet';

  let renaming = $state<string>();
  let name = $state('');
  /** The name the field opened with: left alone, nothing is written. */
  let was = '';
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
  /** Chosen already by who uses it now, which may not be what the menu ticked: nothing is written. */
  function use(id: string, trust: string) {
    if ((house.screens.find((x) => x.id === id)?.trust ?? 'shared') !== trust)
      void run(() => later.saveScreen(id, { trust }));
  }
  function more(s: Screen, at: Element) {
    const moved = () => (house.screens.some((x) => x.id === s.id) ? undefined : `${s.name} was signed out meanwhile.`);
    const lines: MenuItems = [
      ...trustOptions.map((o) => ({
        label: o.label,
        note: o.note,
        checked: (s.trust ?? 'shared') === o.value,
        run: () => use(s.id, o.value),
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
          name = was = s.name;
        },
      },
      { label: s.this ? 'Sign out of this device' : 'Sign out', run: () => (out = s.id) },
    ];
    menu.open(
      lines.map((line) => line && { ...line, moved }),
      { at, title: s.name },
    );
  }
  async function remove(s: Screen) {
    out = undefined;
    if (s.this) return void signOut();
    if (await run(() => later.removeScreen(s.id))) notices.say(`Signed out of ${s.name}.`);
  }

  // TV apps: only an address and the name we gave it. Nothing else is known about them.
  /** What is typed and not saved, by address: the rest of the list stays the server's, which another device may change. */
  let typed = $state.raw<Record<string, string>>({});
  const apps = $derived(
    (houseSettings.now?.names ?? []).map((d) => ({ ...d, was: d.name, name: typed[d.addr] ?? d.name })),
  );
  const changed = $derived(apps.filter((d) => d.name.trim() !== d.was));
  function type(d: { addr: string; was: string }, to: string) {
    const { [d.addr]: _, ...others } = typed;
    // Typed back to what it is: it follows the server again.
    typed = to === d.was ? others : { ...others, [d.addr]: to };
  }
  /** The list is saved whole: so over what it is by now, or a name given on another screen since would go. */
  async function saveNames() {
    if (!changed.length) return;
    const mine = Object.fromEntries(changed.map((d) => [d.addr, d.name.trim()]));
    try {
      const names = (await api.house()).names ?? [];
      if (await houseSettings.set({ names: names.map((d) => ({ ...d, name: mine[d.addr] ?? d.name })) }))
        typed = Object.fromEntries(Object.entries(typed).filter(([addr, n]) => n.trim() !== mine[addr]));
    } catch (err) {
      notices.fail(err);
    }
  }
</script>

<section>
  <h2 class="t-head">Signed-in devices</h2>
  <Item id="screens">
    {#if !data.screens().data}
      <!-- Not an empty list: this device at least is on it, so there is always something to show or to say. -->
      {#if data.screens().error}
        <Unread
          title="Couldn't load the devices"
          why={data.screens().error!.message}
          busy={data.screens().busy}
          again={() => data.screens().refresh()}
        />
      {:else}<Skeleton w="60%" /><Skeleton w="40%" />{/if}
    {/if}
    <ul data-nav="list">
      {#each list as s (s.id)}
        <li>
          <span class={['kind ink-2', { off: !s.online && !s.this }]}>
            <Icon name={KIND[s.kind] ?? 'desktop'} size={1.5} />
          </span>
          {#if renaming === s.id}
            <form
              onsubmit={(e) => {
                e.preventDefault();
                if (name.trim() === was) renaming = undefined;
                else if (name.trim())
                  void run(() => later.saveScreen(s.id, { name: name.trim() })).then((ok) => {
                    if (ok) renaming = undefined;
                  });
              }}
            >
              <Field bind:value={name} label="Device name" quiet maxlength={40} autofocus />
              <Button kind="primary" type="submit" disabled={!name.trim()}>Save</Button>
              <Button kind="quiet" onclick={() => (renaming = undefined)}>Cancel</Button>
            </form>
          {:else if out === s.id}
            <span class="ask">
              <span class="words">
                <span class="t-label">Sign out of {s.name}?</span>
                <span class="t-small ink-2">To sign in again it needs the household password or a pairing code.</span>
              </span>
              <Button size="s" onclick={() => void remove(s)}>Sign out</Button>
              <Button size="s" kind="quiet" onclick={() => (out = undefined)}>Cancel</Button>
            </span>
          {:else}
            <span class="words">
              <span class="t-label cut-2">{s.name}</span>
              <span class="t-small ink-2 num">
                {seen(s)}, {trustName(s.trust).toLowerCase()}{s.first ? ', has priority' : ''}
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
    title="Household password"
    note={data.house().data?.passwordSetBy
      ? 'Signs in a new device.'
      : 'Signs in a new device. If it is forgotten, reset it on the server: see Install in the docs.'}
  >
    <Password />
  </Item>
  <Item
    id="pair"
    title="Pair a new device"
    note="Open Tallylamp on the new device. It shows a pairing code, or asks for the household password."
  >
    <div><Button icon="plus" href={router.href('pair')}>Enter pairing code</Button></div>
  </Item>
</section>

<section>
  <h2 class="t-head">Troubleshooting</h2>
  <Item
    id="logs"
    title="Device logs"
    note="Addresses and passwords are removed when a log arrives. Logs are kept for one month and sent nowhere."
  >
    <Logs />
  </Item>
</section>

<section>
  <h2 class="t-head">Other TV apps using this connection</h2>
  <Item id="apps" read={!apps.length}>
    {#if apps.length}
      <form
        class="apps"
        onsubmit={(e) => {
          e.preventDefault();
          void saveNames();
        }}
      >
        <p class="t-body ink-2">
          Other TV apps that play straight from the server have no name, only an address. The name you type here is what
          everyone sees, as in “Living room TV is watching”.
        </p>
        {#each apps as d (d.addr)}
          <Field
            value={d.name}
            oninput={(e) => type(d, e.currentTarget.value)}
            label={d.addr}
            placeholder="Living room TV"
            maxlength={40}
            hint={d.seen ? `Last watched ${midway(ago(d.seen, clock.minute))}` : undefined}
          />
        {/each}
        {#if changed.length}<div>
            <Button kind="primary" type="submit" busy={houseSettings.saving}>Save device names</Button>
          </div>{/if}
      </form>
    {:else if houseSettings.now}
      <EmptyState
        small
        title="No other TV apps yet"
        say="When another TV app uses this provider connection, you can name it here."
      />
    {:else if houseSettings.answer.error}
      <Unread
        title="Couldn't load the other TV apps"
        why={houseSettings.answer.error.message}
        busy={houseSettings.answer.busy}
        again={() => houseSettings.answer.refresh()}
      />
    {:else}
      <Skeleton w="60%" />
    {/if}
  </Item>
</section>

<style>
  li {
    display: flex;
    align-items: center;
    gap: var(--s16);
    min-height: 3.5rem;
    padding-block: var(--s8);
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
  /* Where the words or the field would be a few letters beside the buttons, the buttons go below. */
  form,
  .ask {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
    min-width: 0;
  }
  form > :global(.field) {
    flex: 1 1 9rem;
  }
  .ask {
    gap: var(--s8) var(--s16);
  }
  .ask > .words {
    flex-basis: 14rem;
  }
  .apps {
    display: grid;
    gap: var(--s16);
  }
  /* Large text on a phone: the drawing of a device would leave its name a few letters. */
  @media (max-width: 18rem) {
    .kind {
      display: none;
    }
    li {
      gap: var(--s8);
    }
    li > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
</style>
