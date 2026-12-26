<script lang="ts">
  import Avatar from '../../frame/Avatar.svelte';
  import { ApiError, invalidate, notices, session, type Profile, type ProfileRequest } from '../../lib/api';
  import { Button, Chips, Field, PinPad, Sheet } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /**
   * One person: name, color, grown-up or kid, PIN, and for a kid what they may see. A house with a kid in it needs a PIN on
   * every adult, so when that is what stands in the way, the PINs are set right here instead of being an error.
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
    { value: 'music', label: 'Violet' },
    { value: 'general', label: 'Grey' },
  ];
  const people = $derived(session.boot?.profiles ?? []);

  let name = $state('');
  let kind = $state<string>('adult');
  let color = $state('news');
  let sees = $state('kids');
  /** undefined: as it was. Empty: none. */
  let pin = $state<string>();
  /** Whose PIN is being typed: this one's, or that of an adult who needs one before a kid can join. */
  let setting = $state<'own' | Profile>();
  let wrong = $state<string>();
  let busy = $state(false);
  let sure = $state(false);
  let filled = false;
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
  });

  const hasPin = $derived(pin === undefined ? !!person?.hasPin : pin !== '');
  /** Adults who would be one press away for a kid. */
  const bare = $derived(
    kind === 'kid' ? people.filter((p) => p.kind === 'adult' && !p.hasPin && p.id !== person?.id) : [],
  );

  async function run(work: () => Promise<unknown>): Promise<boolean> {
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
    const e: ProfileRequest = {
      name: name.trim(),
      kind,
      color,
      ...(pin !== undefined ? { pin } : {}),
      ...(kind === 'kid' ? { sees } : {}),
    };
    if (await run(() => (person ? later.saveProfile(person.id, e) : later.addProfile(e)))) {
      invalidate('home', 'guide', 'browse', 'shelves', 'search');
      notices.say(person ? `${e.name} is saved.` : `${e.name} can watch now.`, { kind: 'good' });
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
    if (!(await run(() => later.saveProfile(who.id, { name: who.name, kind: who.kind, color: who.color, pin: p }))))
      return wrong;
    setting = undefined;
    return undefined;
  }
  async function remove() {
    if (!person) return;
    const gone = person;
    if (await run(() => later.removeProfile(gone.id))) {
      notices.say(`${gone.name} is gone, with everything they saved.`);
      open = false;
    }
  }
</script>

<Sheet bind:open title={person ? person.name : 'Someone new'}>
  {#if setting}
    <div class="pin">
      <PinPad
        label={setting === 'own' ? `A PIN for ${name.trim() || 'them'}` : `A PIN for ${setting.name}`}
        ok="Set"
        onpin={typed}
      />
      <Button kind="quiet" onclick={() => (setting = undefined)}>Not now</Button>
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
        <h3 class="t-label ink-2">Who they are</h3>
        <Chips
          label="Who they are"
          wrap
          value={kind}
          chips={[
            { value: 'adult', label: 'A grown-up' },
            { value: 'kid', label: 'A kid' },
          ]}
          onchange={(k) => (kind = k)}
        />
      </div>
      {#if kind === 'kid'}
        <div class="group">
          <h3 class="t-label ink-2">What they may see</h3>
          <div class="reach" role="radiogroup" aria-label="What they may see">
            {#each [{ id: 'kids', name: "Kids' things", say: "Kids' channels, family and animated movies and shows. Nothing else can be found or opened." }, { id: 'family', name: 'Everything for the family', say: 'All of it, except what is for adults only.' }] as r (r.id)}
              <button type="button" role="radio" aria-checked={sees === r.id} onclick={() => (sees = r.id)}>
                <span class="t-label">{r.name}</span><span class="t-small ink-2">{r.say}</span>
              </button>
            {/each}
          </div>
        </div>
      {/if}
      {#if bare.length}
        <div class="need" role="note">
          <p class="t-label">Grown-ups need a PIN first</p>
          <p class="t-body ink-2">Otherwise a kid could simply switch to them.</p>
          <div class="who">
            {#each bare as p (p.id)}<Button icon="lock" onclick={() => (setting = p)}>
                Set one for {p.name}
              </Button>{/each}
          </div>
        </div>
      {/if}
      <div class="group">
        <h3 class="t-label ink-2">PIN</h3>
        <p class="t-body">
          {pin
            ? 'A new PIN, once you save.'
            : hasPin
              ? 'Has a PIN.'
              : pin === ''
                ? 'No PIN, once you save.'
                : 'No PIN: anyone can switch to them.'}
        </p>
        <div class="who">
          <Button icon="lock" onclick={() => (setting = 'own')}>{hasPin ? 'Change it' : 'Set a PIN'}</Button>
          {#if hasPin}<Button kind="quiet" onclick={() => (pin = '')}>Remove it</Button>{/if}
        </div>
      </div>
      {#if person && people.length > 1}
        <div class="group last">
          {#if sure}
            <p class="t-body">
              {person.name}'s favorites, watchlist, history and places in movies go too. This can't be undone.
            </p>
            <div class="who">
              <Button icon="trash" {busy} onclick={() => void remove()}>Yes, remove {person.name}</Button>
              <Button kind="quiet" onclick={() => (sure = false)}>Keep them</Button>
            </div>
          {:else}
            <div>
              <Button kind="quiet" icon="trash" class="out" onclick={() => (sure = true)}>Remove {person.name}</Button>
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
        {person ? 'Save' : 'Add them'}
      </Button>
    {/if}
  {/snippet}
</Sheet>

<style>
  form {
    display: grid;
    gap: var(--s24);
  }
  .face {
    display: flex;
    align-items: center;
    gap: var(--s16);
  }
  .face > :global(.field) {
    flex: 1;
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
