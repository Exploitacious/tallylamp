<script lang="ts">
  import { data } from '../lib/api';
  import { laterData } from '../lib/api/later';
  import { change, changeMany, restore } from '../lib/channels/edit';
  import { changes, moved } from '../lib/channels/words';
  import {
    Button,
    Chips,
    Field,
    menu,
    Pending,
    Plate,
    Sheet,
    Skeleton,
    Stepper,
    Switch,
    type MenuItems,
  } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';
  import PickChannel from './PickChannel.svelte';

  /** What the household calls a channel, its number and logo, when its programs are on, and whether it asks for a PIN. */
  interface Props {
    open: boolean;
    of: string | undefined;
  }
  let { open = $bindable(), of }: Props = $props();

  const page = $derived(open && of ? data.channel(of) : undefined);
  const c = $derived(page?.data);
  const groups = $derived(open ? laterData.groups().data?.groups.filter((g) => g.kind === 'house') : undefined);
  /** What was pressed is shown until the card says it, so that a second press goes on from the first. */
  let shift = $state<number>();
  let picked = $state.raw<string[]>();
  const inside = $derived(picked ?? (groups ?? []).filter((g) => g.keys?.includes(of ?? '')).map((g) => g.id));

  let name = $state<string>();
  let number = $state<string>();
  let logo = $state<'' | 'channel' | 'address'>('');
  let address = $state('');
  let busy = $state(false);
  // By value: the page hands the key over anew with every refresh, and a refresh must not clear what is being typed.
  const which = $derived(open ? of : undefined);
  $effect(() => {
    if (which === undefined) return;
    name = number = undefined;
    shift = picked = undefined;
    logo = '';
    address = '';
    refused = {};
  });
  const title = $derived(c?.card.title ?? '');
  const told = $derived(changes(c?.edit, c?.was));
  const nameNow = $derived(name ?? title);
  const numberNow = $derived(number ?? String(c?.card.number ?? ''));
  /** Everything this sheet writes goes one after another, and closing waits for it. */
  const pending = new Pending();
  let queue: Promise<unknown> = Promise.resolve();
  function run(work: () => Promise<boolean>): Promise<boolean> {
    const mine = queue.then(async () => {
      busy = true;
      const ok = await work();
      busy = false;
      return ok;
    });
    queue = mine;
    return pending.track(mine);
  }
  /**
   * Name and number are saved as the rest of this sheet is: at once, when the field is left or on Enter. A button of their own
   * halfway down let "Done" drop what had been typed. An emptied field goes back to what it was.
   */
  /** What was sent and may not be on the card yet. */
  let asked: { key?: string; name?: string; number?: number } = {};
  /** What the server did not take and is still in the fields. */
  let refused = $state<{ name?: boolean; number?: boolean }>({});
  /** Typed back to what the field says without it, a draft is none: it follows the card again, another device's too. */
  function draft(field: 'name' | 'number', typed: string): string | undefined {
    const sent = asked.key === of ? asked[field] : undefined;
    return typed === String(sent ?? (field === 'name' ? title : (c?.card.number ?? ''))) ? undefined : typed;
  }
  let nameField = $state<HTMLInputElement>();
  let numberField = $state<HTMLInputElement>();
  /** One save after another: what is left while one is on its way goes after it, and is not dropped. */
  function save(): void {
    if (!of || !c) return;
    const key = of;
    if (asked.key !== key) asked = { key };
    // An emptied field goes back to what it was. The other one is still sent.
    if (name !== undefined && !name.trim()) {
      name = undefined;
      refused.name = false;
    }
    if (number === '') {
      number = undefined;
      refused.number = false;
    }
    // A field nobody has touched since says what was sent last. The card may still say what was there before it, and would
    // be sent back over it.
    const next = (name ?? asked.name ?? title).trim();
    const digits = number ?? String(asked.number ?? c.card.number ?? 0);
    const set = {
      ...(next !== (asked.name ?? title) ? { name: next } : {}),
      ...(Number(digits) !== (asked.number ?? c.card.number ?? 0) ? { number: Number(digits) } : {}),
    };
    if (set.name === undefined && set.number === undefined) {
      // Typed back to what it is: nothing is waiting to be saved anymore.
      if (next === title && Number(digits) === (c.card.number ?? 0)) refused = {};
      return;
    }
    asked = { ...asked, ...set };
    const say = set.name === undefined ? undefined : `Renamed to ${set.name}.`;
    void run(async () => {
      const taken = await change(key, set, say);
      // Read again, the card says it: what was sent is no longer what there is to compare with. Closing does not wait
      // for that.
      if (taken)
        void page?.refresh().then(() => {
          if (asked.name === set.name) delete asked.name;
          if (asked.number === set.number) delete asked.number;
        });
      // What a field was refused stays said until that field has been saved: the button to discard it stays with it.
      if (taken) {
        if (set.name !== undefined && name?.trim() === set.name) name = undefined;
        if (set.number !== undefined && Number(number) === set.number) number = undefined;
        refused = { name: refused.name && set.name === undefined, number: refused.number && set.number === undefined };
      } else {
        asked = { key }; // refused: what is in the fields stays, and can be sent again
        refused = { name: refused.name || set.name !== undefined, number: refused.number || set.number !== undefined };
      }
      return taken;
    });
  }
  /**
   * What Done, Esc and Back wait for: what is in the fields, sent if it has not been, and every other write on its way. Refused,
   * the sheet stays with what was typed, and the cursor goes to it.
   */
  function settle(): true | Promise<boolean> {
    save();
    const may = pending.settle();
    if (may === true) return true;
    return may.then((ok) => {
      if (!ok) (refused.name ? nameField : refused.number ? numberField : undefined)?.focus();
      return ok;
    });
  }
  async function done() {
    if (await settle()) open = false;
  }
  /** Leaving a field saves it, but not for the button that throws it away. */
  function left(e: FocusEvent) {
    if (!(e.relatedTarget as Element | null)?.closest('[data-discard]')) save();
  }
  function discard() {
    name = number = undefined;
    refused = {};
    open = false;
  }
  const setLogo = async (v: string) => {
    if (of && (await run(() => change(of, { logo: v })))) logo = '';
  };

  /** Chosen already by the logo it has now, which may not be what the menu ticked: nothing is written. */
  const wear = (to: string) => void ((c?.edit?.logo ?? '') !== to && setLogo(to));
  const logoLines = (had: string): MenuItems => [
    { label: 'Original logo', checked: !had, run: () => wear('') },
    { label: 'Use another channel’s logo', run: () => (logo = 'channel') },
    { label: 'Use image URL', run: () => (logo = 'address') },
    { label: 'None', checked: had === 'none', run: () => wear('none') },
  ];
  const logos = (at: Element) => menu.open(logoLines(c?.edit?.logo ?? ''), { at, title: 'Logo' });
  /** The chips say one press at a time: on a chosen group it takes the channel out, on another it puts it in. */
  async function into(group: string) {
    if (!of) return;
    const had = inside.includes(group);
    const mine = (picked = had ? inside.filter((g) => g !== group) : [...inside, group]);
    const change = { keys: [of], set: {}, ...(had ? { outOf: [group] } : { into: [group] }) };
    if (await run(() => changeMany(change))) await laterData.groups().refresh();
    if (picked === mine) picked = undefined;
  }
  async function moveTimes(to: number) {
    if (!of) return;
    const key = of;
    shift = to;
    if (await run(() => change(key, { shift: to }))) await page?.refresh();
    if (shift === to) shift = undefined;
  }
</script>

<Sheet bind:open title="Edit channel" size="s" {settle}>
  {#if c && of}
    <div class="all">
      <div class="head">
        <Plate name={title} logo={c.card.logo} plate={c.card.plate} hue={c.card.hue} width={6} />
        <div>
          <p class="t-head">{title}</p>
          <p class="t-small ink-2">{told.length ? told.join(', ') : 'Provider default'}</p>
        </div>
      </div>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="fields" onfocusout={left} onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), save())}>
        <Field
          value={nameNow}
          oninput={(e) => (name = draft('name', e.currentTarget.value))}
          bind:el={nameField}
          label="Name"
          maxlength={60}
          error={refused.name ? 'Not saved.' : undefined}
        />
        <Field
          value={numberNow}
          oninput={(e) => (number = draft('number', e.currentTarget.value.replace(/\D/g, '')))}
          bind:el={numberField}
          label="Number"
          inputmode="numeric"
          maxlength={5}
          hint="If another channel has this number, the two usually swap numbers."
          error={refused.number ? 'Not saved.' : undefined}
        />
      </div>
      <div class="row">
        <span class="t-label">Logo</span>
        <Button size="s" onclick={(e) => logos(e.currentTarget)}>Choose logo</Button>
      </div>
      {#if logo === 'channel'}
        <PickChannel label="Channel to copy from" but={of} onpick={(x) => void setLogo(x.key)} />
      {:else if logo === 'address'}
        <form onsubmit={(e) => (e.preventDefault(), void setLogo(address))}>
          <Field
            bind:value={address}
            label="Image URL"
            type="url"
            hint="The image is saved on your server."
            data-autofocus
          />
          <Button type="submit" disabled={!address.trim()} {busy}>Use image</Button>
        </form>
      {/if}
      <Stepper
        value={shift ?? c.edit?.shift ?? 0}
        label="Listing times"
        note="Move this channel's listings earlier or later if they are wrong."
        min={-720}
        max={720}
        step={15}
        words={moved}
        onchange={(v) => void moveTimes(v)}
      />
      <Switch
        checked={!!c.edit?.locked}
        label="Locked"
        note={c.lockedBy?.length
          ? `Locked because ${c.lockedBy.join(', ')} is locked.`
          : 'An adult PIN is needed on shared devices and for child profiles.'}
        save={async (on) => {
          const taken = await run(() => change(of, { locked: on }));
          // Closing does not wait for the reading; the switch does.
          if (taken) await page?.refresh();
          return taken;
        }}
      />
      {#if !groups && laterData.groups().error}
        <Unread
          title="Couldn't load the household groups"
          why={laterData.groups().error!.message}
          busy={laterData.groups().busy}
          again={() => laterData.groups().refresh()}
        />
      {:else if !groups}
        <Skeleton w="60%" />
      {:else if groups.length}
        <div class="groups">
          <span class="t-label">Household groups</span>
          <Chips
            label="Household groups"
            wrap
            chips={groups.map((g) => ({ value: g.id, label: g.name }))}
            value={inside}
            onchange={(g) => void into(g)}
          />
        </div>
      {/if}
    </div>
  {:else if page?.error}
    <Unread title="Couldn't load this channel" why={page.error.message} busy={page.busy} again={() => page.refresh()} />
  {:else}
    <Skeleton h="12rem" />
  {/if}
  {#snippet actions()}
    {#if of && (c?.edit || told.length)}
      <Button kind="quiet" {busy} onclick={() => void run(() => restore(of, c?.was?.name ?? title))}>
        Reset to provider default
      </Button>
    {/if}
    {#if refused.name || refused.number}
      <!-- A press with a mouse or a finger leaves the focus in the field, so that nothing is saved on the way here. -->
      <Button kind="quiet" data-discard onmousedown={(e) => e.preventDefault()} onclick={discard}>
        Discard changes
      </Button>
    {/if}
    <!-- A phone's browser may not take the focus to a button: what was typed is saved by this press as well. -->
    <Button onclick={() => void done()}>Done</Button>
  {/snippet}
</Sheet>

<style>
  .all {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s16);
  }
  /* The name goes under the logo where large text leaves it no room beside. */
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s12);
  }
  .head > div {
    flex: 1 1 6rem;
    min-width: 0;
  }
  form,
  .fields {
    display: grid;
    gap: var(--s12);
    justify-items: start;
  }
  form > :global(:not(button)),
  .fields > :global(*) {
    width: 100%;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s12);
  }
  .groups {
    display: grid;
    gap: var(--s8);
  }
</style>
