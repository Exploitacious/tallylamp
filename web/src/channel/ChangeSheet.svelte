<script lang="ts">
  import { data } from '../lib/api';
  import { laterData } from '../lib/api/later';
  import { change, changeMany, restore } from '../lib/channels/edit';
  import { changes, moved } from '../lib/channels/words';
  import { Button, Chips, Field, menu, Plate, Sheet, Skeleton, Stepper, Switch } from '../lib/ui';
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
  const inside = $derived((groups ?? []).filter((g) => g.keys?.includes(of ?? '')).map((g) => g.id));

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
    logo = '';
    address = '';
  });
  const title = $derived(c?.card.title ?? '');
  const told = $derived(changes(c?.edit, c?.was));
  const nameNow = $derived(name ?? title);
  const numberNow = $derived(number ?? String(c?.card.number ?? ''));
  async function run(work: () => Promise<boolean>) {
    busy = true;
    const ok = await work();
    busy = false;
    return ok;
  }
  /**
   * Name and number are saved as the rest of this sheet is: at once, when the field is left or on Enter. A button of their own
   * halfway down let "Done" drop what had been typed. An emptied field goes back to what it was.
   */
  /** What was sent and may not be on the card yet. */
  let asked: { key?: string; name?: string; number?: number } = {};
  let sending: Promise<void> = Promise.resolve();
  /** One save after another: what is left while one is on its way goes after it, and is not dropped. */
  function save(): void {
    if (!of || !c) return;
    const next = nameNow.trim();
    if (!next || !numberNow) return void (name = number = undefined);
    if (!/^\d{0,5}$/.test(numberNow)) return;
    const key = of;
    if (asked.key !== key) asked = { key };
    const set = {
      ...(next !== (asked.name ?? title) ? { name: next } : {}),
      ...(Number(numberNow) !== (asked.number ?? c.card.number ?? 0) ? { number: Number(numberNow) } : {}),
    };
    if (set.name === undefined && set.number === undefined) return;
    asked = { ...asked, ...set };
    const say = set.name === undefined ? undefined : `Renamed to ${set.name}.`;
    sending = sending.then(async () => {
      if (await run(() => change(key, set, say))) {
        if (set.name !== undefined && name?.trim() === set.name) name = undefined;
        if (set.number !== undefined && Number(number) === set.number) number = undefined;
      } else asked = { key }; // refused: what is in the fields stays, and can be sent again
    });
  }
  const setLogo = async (v: string) => {
    if (of && (await run(() => change(of, { logo: v })))) logo = '';
  };
  function logos(at: Element) {
    menu.open(
      [
        { label: 'Original logo', checked: !c?.edit?.logo, run: () => void setLogo('') },
        { label: 'Use another channel’s logo', run: () => (logo = 'channel') },
        { label: 'Use image URL', run: () => (logo = 'address') },
        { label: 'None', checked: c?.edit?.logo === 'none', run: () => void setLogo('none') },
      ],
      { at, title: 'Logo' },
    );
  }
  const into = (ids: string | string[]) => {
    if (!of) return;
    const now = [ids].flat();
    const more = now.filter((g) => !inside.includes(g));
    const less = inside.filter((g) => !now.includes(g));
    void run(() => changeMany({ keys: [of], set: {}, into: more, outOf: less }));
  };
</script>

<Sheet bind:open title="Edit channel" size="s">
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
      <div
        class="fields"
        onfocusout={save}
        onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), save())}
      >
        <Field value={nameNow} oninput={(e) => (name = e.currentTarget.value)} label="Name" maxlength={60} />
        <Field
          value={numberNow}
          oninput={(e) => (number = e.currentTarget.value.replace(/\D/g, ''))}
          label="Number"
          inputmode="numeric"
          maxlength={5}
          hint="If another channel has this number, that channel moves to a free one."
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
        value={c.edit?.shift ?? 0}
        label="Listing times"
        note="Move this channel's listings earlier or later if they are wrong."
        min={-720}
        max={720}
        step={15}
        words={moved}
        onchange={(v) => void run(() => change(of, { shift: v }))}
      />
      <Switch
        checked={!!c.edit?.locked}
        label="Locked"
        note={c.lockedBy?.length
          ? `Locked because ${c.lockedBy.join(', ')} is locked.`
          : 'An adult PIN is needed on shared devices and for child profiles.'}
        onchange={(on) => void run(() => change(of, { locked: on }))}
      />
      {#if groups?.length}
        <div class="groups">
          <span class="t-label">Household groups</span>
          <Chips
            label="Household groups"
            wrap
            chips={groups.map((g) => ({ value: g.id, label: g.name }))}
            value={inside}
            onchange={into}
          />
        </div>
      {/if}
    </div>
  {:else}
    <Skeleton h="12rem" />
  {/if}
  {#snippet actions()}
    {#if of && (c?.edit || told.length)}
      <Button kind="quiet" {busy} onclick={() => void run(() => restore(of, c?.was?.name ?? title))}>
        Reset to provider default
      </Button>
    {/if}
    <!-- A phone's browser may not take the focus to a button: what was typed is saved by this press as well. -->
    <Button onclick={() => (save(), (open = false))}>Done</Button>
  {/snippet}
</Sheet>

<style>
  .all {
    display: grid;
    gap: var(--s16);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--s12);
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
