<script lang="ts">
  import { untrack } from 'svelte';
  import Avatar from '../../frame/Avatar.svelte';
  import { ApiError, invalidate, notices, session, type Profile, type ProfileRequest } from '../../lib/api';
  import { Button, Chips, Field, Pending, PinPad, Sheet } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /**
   * One profile: name, color, adult or child, PIN, and for a child what they may see. With a child among them every adult
   * needs a PIN, so when that is what stands in the way, the PINs are set right here instead of being an error.
   */
  interface Props {
    open: boolean;
    /** Nobody yet: a new one. */
    person: Profile | undefined;
  }
  let { open = $bindable(), person }: Props = $props();
  const COLORS = [
    { value: 'news', label: 'Blue' },
    { value: 'sport', label: 'Green' },
    { value: 'film', label: 'Pink' },
    { value: 'kids', label: 'Yellow' },
    { value: 'docs', label: 'Teal' },
    { value: 'music', label: 'Purple' },
    { value: 'general', label: 'Gray' },
  ];
  const people = $derived(session.boot?.profiles ?? []);
  const REACH = [
    {
      id: 'kids',
      name: 'Children and family titles',
      say: "Children's channels, and family and animated movies and shows. Nothing else appears, not even in search.",
    },
    {
      id: 'family',
      name: 'All except adult content',
      say: 'General TV, movies and shows. Only adult content is blocked.',
    },
  ];

  let name = $state('');
  let kind = $state<string>('adult');
  let color = $state('news');
  let sees = $state('kids');
  /** undefined: unchanged. Empty: none. */
  let pin = $state<string>();
  /** Whose PIN is being typed: this one's, or that of an adult who needs one before a kid can join. */
  let setting = $state<'own' | Profile>();
  let wrong = $state<string>();
  let busy = $state(false);
  let sure = $state(false);
  let filled = false;
  const fields = (): ProfileRequest => ({ name: name.trim(), kind, color, ...(kind === 'kid' ? { sees } : {}) });
  /** The form as it was filled in, to tell what was changed in it. */
  let began: ProfileRequest = {};
  $effect.pre(() => {
    if (!open) {
      filled = false;
      return;
    }
    if (filled) return;
    filled = true;
    name = person?.name ?? '';
    kind = person?.kind ?? 'adult';
    const taken = new Set(people.map((p) => p.color));
    color = person?.color ?? COLORS.find((c) => !taken.has(c.value))?.value ?? 'general';
    sees = person?.sees || 'kids';
    pin = undefined;
    setting = undefined;
    wrong = undefined;
    sure = false;
    began = untrack(fields);
  });

  const hasPin = $derived(pin === undefined ? !!person?.hasPin : pin !== '');
  /** Adults who would be one press away for a kid. */
  const bare = $derived(
    kind === 'kid' ? people.filter((p) => p.kind === 'adult' && !p.hasPin && p.id !== person?.id) : [],
  );

  const pending = new Pending();
  const run = (work: () => Promise<unknown>): Promise<boolean> => pending.track(send(work));
  async function send(work: () => Promise<unknown>): Promise<boolean> {
    busy = true;
    wrong = undefined;
    try {
      await work();
      await session.refresh();
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.message;
      return false;
    } finally {
      busy = false;
    }
  }
  async function save() {
    const form = fields();
    // Of somebody who is there, only what was changed here: the rest may have been changed elsewhere since this opened.
    const e: ProfileRequest = person
      ? Object.fromEntries(Object.entries(form).filter(([k, v]) => v !== began[k as keyof ProfileRequest]))
      : form;
    // A PIN to set, or the removal of one that is there.
    if (pin || (pin === '' && person?.hasPin)) e.pin = pin;
    if (person && !Object.keys(e).length) return void (open = false);
    if (await run(() => (person ? later.saveProfile(person.id, e) : later.addProfile(e)))) {
      invalidate('home', 'guide', 'browse', 'shelves', 'search');
      notices.say(person ? `Saved ${form.name}'s profile.` : `Added ${form.name}'s profile.`, { kind: 'good' });
      open = false;
    }
  }
  async function typed(p: string): Promise<string | undefined> {
    if (setting === 'own') {
      pin = p;
      setting = undefined;
      return undefined;
    }
    const who = setting;
    if (!who) return undefined;
    if (!(await run(() => later.saveProfile(who.id, { pin: p })))) return wrong;
    setting = undefined;
    return undefined;
  }
  async function remove() {
    if (!person) return;
    const gone = person;
    if (await run(() => later.removeProfile(gone.id))) {
      notices.say(`Deleted ${gone.name}'s profile and everything saved with it.`);
      open = false;
    }
  }
</script>

<Sheet bind:open title={person ? person.name : 'New profile'} settle={pending.settle}>
  {#if setting}
    <div class="pin">
      <PinPad
        label={setting === 'own' ? `New PIN for ${name.trim() || 'this profile'}` : `New PIN for ${setting.name}`}
        ok="Set"
        onpin={typed}
      />
      <Button kind="quiet" onclick={() => (setting = undefined)}>Cancel</Button>
    </div>
  {:else}
    <form
      id="person"
      onsubmit={(e) => {
        e.preventDefault();
        if (name.trim() && !bare.length && !busy) void save();
      }}
    >
      <div class="face">
        <Avatar profile={{ name: name || '?', color }} size={5} />
        <Field bind:value={name} label="Name" maxlength={32} autocapitalize="words" autofocus={!person} />
      </div>
      <div class="group">
        <h3 class="t-label ink-2">Color</h3>
        <div class="colors" role="radiogroup" aria-label="Color" data-nav="row">
          {#each COLORS as c (c.value)}
            <button
              type="button"
              role="radio"
              aria-checked={color === c.value}
              aria-label={c.label}
              data-hue={c.value}
              onclick={() => (color = c.value)}
            ></button>
          {/each}
        </div>
      </div>
      <div class="group">
        <h3 class="t-label ink-2">Profile type</h3>
        <Chips
          label="Profile type"
          wrap
          value={kind}
          chips={[
            { value: 'adult', label: 'Adult' },
            { value: 'kid', label: 'Child' },
          ]}
          onchange={(k) => (kind = k)}
        />
      </div>
      {#if kind === 'kid'}
        <div class="group">
          <h3 class="t-label ink-2">Allowed content</h3>
          <div class="reach" role="radiogroup" aria-label="Allowed content">
            {#each REACH as r (r.id)}
              <button type="button" role="radio" aria-checked={sees === r.id} onclick={() => (sees = r.id)}>
                <span class="t-label">{r.name}</span><span class="t-small ink-2">{r.say}</span>
              </button>
            {/each}
          </div>
        </div>
      {/if}
      {#if bare.length}
        <div class="need" role="note">
          <p class="t-label">Set a PIN for each adult profile</p>
          <p class="t-body ink-2">Otherwise a child could switch to one of them.</p>
          <div class="who">
            {#each bare as p (p.id)}<Button icon="lock" onclick={() => (setting = p)}>
                Set PIN for {p.name}
              </Button>{/each}
          </div>
        </div>
      {/if}
      <div class="group">
        <h3 class="t-label ink-2">PIN</h3>
        <p class="t-body">
          {pin
            ? 'Save to apply the new PIN.'
            : hasPin
              ? 'PIN set.'
              : pin === ''
                ? 'Save to remove the PIN.'
                : 'Anyone can choose this profile without a PIN.'}
        </p>
        <div class="who">
          <Button icon="lock" onclick={() => (setting = 'own')}>{hasPin ? 'Change PIN' : 'Set a PIN'}</Button>
          {#if hasPin}<Button kind="quiet" onclick={() => (pin = '')}>Remove PIN</Button>{/if}
        </div>
      </div>
      {#if person && people.length > 1}
        <div class="group last">
          {#if sure}
            <!-- It opens at the end of the form: the question and both answers are brought into sight together. -->
            <div class="ask" {@attach (el) => el.scrollIntoView({ block: 'nearest' })}>
              <p class="t-body">
                Deleting {person.name}'s profile also deletes their favorites, watchlist, viewing history and saved
                places. This can't be undone.
              </p>
              <div class="who">
                <Button icon="trash" {busy} onclick={() => void remove()}>Delete profile</Button>
                <Button kind="quiet" onclick={() => (sure = false)}>Keep profile</Button>
              </div>
            </div>
          {:else}
            <div>
              <Button kind="quiet" icon="trash" class="out" onclick={() => (sure = true)}>Delete profile</Button>
            </div>
          {/if}
        </div>
      {/if}
      {#if wrong}<p class="t-label" role="alert">{wrong}</p>{/if}
    </form>
  {/if}
  {#snippet actions()}
    {#if !setting}
      <Button onclick={() => (open = false)}>Cancel</Button>
      <Button kind="primary" type="submit" form="person" {busy} disabled={!name.trim() || bare.length > 0}>
        {person ? 'Save' : 'Add profile'}
      </Button>
    {/if}
  {/snippet}
</Sheet>

<style>
  form {
    display: grid;
    gap: var(--s24);
  }
  /* The name's field stands under the face where large text leaves none beside it. */
  .face {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s16);
  }
  .face > :global(.field) {
    flex: 1 1 8rem;
  }
  .group {
    display: grid;
    gap: var(--s8);
  }
  .colors {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s12);
    padding: var(--s4);
  }
  .colors button {
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 0.75rem;
    corner-shape: squircle;
    background: var(--mark);
  }
  .colors [aria-checked='true'] {
    outline: 2px solid var(--ink-1);
    outline-offset: 3px;
  }
  .reach {
    display: grid;
    gap: 2px;
  }
  .reach button {
    display: grid;
    gap: 0.125rem;
    padding: var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  .reach [aria-checked='true'] {
    box-shadow: inset 0 0 0 2px var(--ink-1);
  }
  .need {
    display: grid;
    gap: var(--s8);
    padding: var(--s16);
    border-radius: var(--round);
    background: var(--glass-2);
    box-shadow: inset 3px 0 var(--warn);
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .need .who :global(.plain) {
    background: var(--glass-3);
  }
  .ask {
    display: grid;
    gap: var(--s8);
    scroll-margin-block: var(--s16);
  }
  .last {
    padding-top: var(--s16);
    border-top: 1px solid var(--line-1);
  }
  .last :global(.out) {
    margin-left: calc(-1 * var(--s12));
  }
  .pin {
    display: grid;
    justify-items: center;
    gap: var(--s16);
    padding-block: var(--s16);
  }
</style>
