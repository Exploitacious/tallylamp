<script lang="ts">
  import { ApiError, session, type Catalog, type SourceSettings } from '../../lib/api';
  import { count } from '../../lib/format/words';
  import { Button, Field, Icon } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /** Step 1: where the channels come from, proved by asking, and then a name and the household password. */
  interface Props {
    ondone: () => void;
  }
  let { ondone }: Props = $props();

  let token = $state('');
  let source = $state<
    Required<Pick<SourceSettings, 'url' | 'username' | 'password' | 'adminKey' | 'tvUsername' | 'tvPassword'>>
  >({
    url: '',
    username: '',
    password: '',
    adminKey: '',
    tvUsername: '',
    tvPassword: '',
  });
  let more = $state(false);
  let found = $state.raw<Catalog>();
  let busy = $state(false);
  let wrong = $state<{ at: 'token' | 'url' | 'login' | 'house' | 'all'; say: string }>();
  let name = $state('');
  let password = $state('');
  let foundBox = $state<HTMLElement>();

  /** What was tested no longer counts once a letter of it changes. */
  const asked = $derived(JSON.stringify([token, source]));
  let tested = $state('');
  const good = $derived(!!found && tested === asked);
  const full = $derived(!!token.trim() && !!source.url.trim() && !!source.username.trim() && !!source.password);

  const clean = (): SourceSettings => {
    const url = source.url.trim();
    return {
      url: /^https?:\/\//i.test(url) || !url ? url : `http://${url}`,
      username: source.username.trim(),
      password: source.password,
      ...(source.adminKey.trim() ? { adminKey: source.adminKey.trim() } : {}),
      ...(source.tvUsername.trim() ? { tvUsername: source.tvUsername.trim(), tvPassword: source.tvPassword } : {}),
    };
  };
  /** The house keeps the time of whoever sets it up: a server in a container often knows none. */
  const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;
  const place = (code: string): NonNullable<typeof wrong>['at'] =>
    (({
      bad_token: 'token',
      engine_denied: 'login',
      engine_unreachable: 'url',
      engine_wrong_address: 'url',
      weak_password: 'house',
      name_needed: 'house',
    })[code] as 'token' | undefined) ?? 'all';

  async function run(work: () => Promise<void>) {
    busy = true;
    wrong = undefined;
    try {
      await work();
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = { at: place(err.code), say: err.message };
    } finally {
      busy = false;
    }
  }
  const test = () =>
    run(async () => {
      const what = asked;
      found = undefined;
      found = await later.setupTest(clean(), token.trim());
      tested = what;
      requestAnimationFrame(() => foundBox?.querySelector('input')?.focus());
    });
  const finish = () =>
    run(async () => {
      const boot = await later.setup({
        token: token.trim(),
        password,
        profile: name.trim(),
        source: clean(),
        zone: zone(),
      });
      session.settle(true);
      session.apply(boot);
      ondone();
    });
  const counts = $derived(
    found
      ? [
          [found.channels, 'channels'],
          [found.films, 'movies'],
          [found.shows, 'shows'],
        ].filter(([n]) => n) // what takes too long to count comes with the first reading
      : [],
  );
</script>

<form
  onsubmit={(e) => {
    e.preventDefault();
    if (busy) return;
    if (!good) void (full && test());
    else if (name.trim() && password.length >= 8) void finish();
  }}
>
  <Field
    bind:value={token}
    label="Setup token"
    hint="Find it in the Tallylamp startup log. With Docker, run docker logs tallylamp."
    error={wrong?.at === 'token' ? wrong.say : undefined}
    autocapitalize="characters"
    autofocus
  />
  <Field
    bind:value={source.url}
    label="Dispatcharr or Xtream server URL"
    inputmode="url"
    placeholder="http://192.168.1.20:9191"
    error={wrong?.at === 'url' ? wrong.say : undefined}
  />
  <div class="two">
    <Field bind:value={source.username} label="Username" />
    <Field
      bind:value={source.password}
      label="Password"
      type="password"
      autocomplete="off"
      error={wrong?.at === 'login' ? wrong.say : undefined}
    />
  </div>

  {#if more}
    <fieldset>
      <legend class="t-label">TV app priority</legend>
      <p class="t-body ink-2">
        Enter the TV app's Dispatcharr login. When the TV app starts playing, Tallylamp stops its own stream.
      </p>
      <div class="two">
        <Field bind:value={source.tvUsername} label="TV app's username" />
        <Field bind:value={source.tvPassword} label="TV app's password" type="password" autocomplete="off" />
      </div>
      <Field
        bind:value={source.adminKey}
        label="Dispatcharr API key"
        type="password"
        autocomplete="off"
        hint="Lets Tallylamp see what the TV is watching, and offer to join it."
      />
    </fieldset>
  {:else}
    <div>
      <Button kind="quiet" size="s" icon="tv" class="more" onclick={() => (more = true)}>
        Set up TV app priority (optional)
      </Button>
    </div>
  {/if}

  {#if wrong?.at === 'all'}<p class="t-label all" role="alert"><Icon name="warn" size={1.25} />{wrong.say}</p>{/if}

  {#if !good}
    <div>
      <Button kind="primary" size="l" type="submit" {busy} disabled={!full}>
        {busy ? 'Testing connection' : 'Test connection'}
      </Button>
    </div>
  {:else}
    <div class="found" bind:this={foundBox}>
      <p class="t-label" role="status"><Icon name="check" size={1.25} />Connection successful. It has:</p>
      <dl>
        {#each counts as [n, what] (what)}
          <div>
            <dd class="t-display num">{count(n as number)}</dd>
            <dt class="t-label ink-2">{what}</dt>
          </div>
        {/each}
      </dl>
      {#if found?.problem}
        <p class="t-label" role="alert">
          <Icon name="warn" size={1.25} />{found.problem} You can continue and fix that later.
        </p>
      {/if}
      <div class="two">
        <Field bind:value={name} label="Your name" autocomplete="given-name" autocapitalize="words" />
        <Field
          bind:value={password}
          label="Household password"
          type="password"
          autocomplete="new-password"
          hint="At least 8 characters. Each new device asks for it once."
          error={wrong?.at === 'house' ? wrong.say : undefined}
        />
      </div>
      <div>
        <Button kind="primary" size="l" type="submit" {busy} disabled={!name.trim() || password.length < 8}>
          Next
        </Button>
      </div>
    </div>
  {/if}
</form>

<style>
  form,
  .found,
  fieldset {
    display: grid;
    gap: var(--s16);
  }
  fieldset {
    margin: 0;
    padding: var(--s16) 0 0;
    border: 0;
    border-top: 1px solid var(--line-1);
  }
  legend {
    float: left;
    padding: 0;
  }
  fieldset p {
    margin-top: calc(-1 * var(--s8));
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
    align-items: start;
    gap: var(--s16);
  }
  form :global(.more) {
    margin-left: calc(-1 * var(--s8));
  }
  .found {
    gap: var(--s24);
    padding-top: var(--s16);
  }
  .found > p,
  .all {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s16) var(--s48);
  }
  dl div {
    display: grid;
  }
</style>
