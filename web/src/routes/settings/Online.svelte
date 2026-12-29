<script lang="ts">
  import { ApiError, notices, type Services } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { Button, Field, Skeleton, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';
  import TraktAccount from './TraktAccount.svelte';
  import Unread from '../../lib/ui/Unread.svelte';

  /**
   * The server's own keys for the two services on the internet it can use, both off until one is entered. Settings, Trakt
   * is here too: one profile's own account.
   */
  const own = router.match?.params.section === 'trakt';
  let s = $state.raw<Services>();
  let busy = $state('');
  let key = $state('');
  let password = $state('');
  let secret = $state('');
  let sure = $state('');
  /** Undefined until somebody types, and once it is typed back: such a field says what the server has. */
  let username = $state<string>();
  let clientId = $state<string>();
  const had = $derived({ username: s?.subtitles.username ?? '', clientId: s?.trakt.clientId ?? '' });
  const user = $derived((username ?? had.username).trim());
  const id = $derived((clientId ?? had.clientId).trim());

  let unread = $state('');
  const read = () => {
    unread = '';
    return later.services().then(
      (v) => (s = v),
      (e: Error) => (unread = e.message),
    );
  };
  $effect(() => {
    if (!own) void read();
  });

  /** What one of the forms has typed stays where it is: only the form that was saved is emptied. */
  const clearSubtitles = () => ((key = password = ''), (username = undefined));
  const clearTrakt = () => ((secret = ''), (clientId = undefined));
  async function doing(what: string, run: () => Promise<Services>, done?: string): Promise<boolean> {
    busy = what;
    sure = '';
    try {
      s = await run();
      if (done) notices.say(done, { kind: 'good' });
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    } finally {
      busy = '';
    }
  }
  async function saveOnline(e: SubmitEvent) {
    e.preventDefault();
    const sent = {
      ...(key.trim() ? { key: key.trim() } : {}),
      // Only what was changed here: the login may have been changed on another screen since this page read it.
      ...(user === had.username ? {} : user ? { username: user } : { signOut: true }),
      ...(password ? { password } : {}),
    };
    if (await doing('online', () => later.saveOpenSubtitles(sent))) clearSubtitles();
  }
  async function saveTrakt(e: SubmitEvent) {
    e.preventDefault();
    const sent = {
      ...(id === had.clientId ? {} : { clientId: id }),
      ...(secret.trim() ? { clientSecret: secret.trim() } : {}),
    };
    const done = 'Saved. Each adult connects their own account in Settings under Trakt.';
    if (await doing('trakt', () => later.saveTraktApp(sent), done)) clearTrakt();
  }
  /** Something to save: a key, or a login that differs. Without a key on the server there is nothing to test. */
  const changed = $derived(!!key.trim() || (!!s?.subtitles.hasKey && (!!password || user !== had.username)));
  /** The same for Trakt: another client ID than the server has, or a secret, which the server never shows. */
  const traktChanged = $derived(!!id && (id !== had.clientId || !!secret.trim()));
  const left = $derived(
    s?.subtitles.left === undefined
      ? ''
      : `${s.subtitles.left}${s.subtitles.allowed ? ` of ${s.subtitles.allowed}` : ''} downloads left today.`,
  );
</script>

{#if own}
  <TraktAccount />
{:else if unread}
  <Unread why={unread} again={read} />
{:else if !s}
  <Skeleton kind="text" w="14rem" />
{:else}
  <section>
    <h2 class="t-head">OpenSubtitles</h2>
    <Item id="opensubtitles">
      <div class="stack">
        <p class="t-body ink-2">
          Find subtitles for movies and episodes on a title's page or during playback. Create an account at
          opensubtitles.com and an API key there, under API consumers.
        </p>
        <p class="t-small ink-2">
          What OpenSubtitles receives, when you search or when an automatic download runs: the title's name or ID, the
          episode, the languages, a fingerprint of the file when it is on your server, and your key and login. Nothing
          about who is watching.
        </p>
        <p class="t-body" role="status">{s.subtitles.on ? `On. ${left}` : 'Not set up yet.'}</p>
        {#if s.subtitles.problem}<p class="t-body warn" role="alert">{s.subtitles.problem}</p>{/if}
        <form onsubmit={saveOnline}>
          <Field
            label="API key"
            type="password"
            autocomplete="off"
            hint={s.subtitles.hasKey ? 'Saved. Enter a new key to replace it.' : undefined}
            bind:value={key}
          />
          <Field
            label="Username"
            autocomplete="off"
            bind:value={() => username ?? had.username, (v) => (username = v === had.username ? undefined : v)}
          />
          <Field
            label="Password"
            type="password"
            autocomplete="new-password"
            hint={s.subtitles.hasPassword ? 'Saved.' : 'Signing in raises the daily limit from 5 downloads to 20.'}
            bind:value={password}
          />
          <div>
            <Button kind="primary" type="submit" disabled={!changed} busy={busy === 'online'}>Save and test</Button>
          </div>
        </form>
        {#if s.subtitles.on}
          <Switch
            checked={!!s.subtitles.auto}
            label="Download missing subtitles automatically"
            note="When an adult starts a video without subtitles in their language, they are downloaded. Each one counts toward the daily limit."
            save={(auto) => doing('auto', () => later.saveOpenSubtitles({ auto }))}
          />
          <div>
            <Button
              kind="quiet"
              onclick={() =>
                sure === 'online'
                  ? void doing('online', later.dropOpenSubtitles, 'The OpenSubtitles key and login are removed.').then(
                      (gone) => gone && clearSubtitles(),
                    )
                  : (sure = 'online')}
            >
              {sure === 'online' ? 'Confirm removal' : 'Remove OpenSubtitles credentials'}
            </Button>
          </div>
          {#if sure === 'online'}
            <p class="t-small ink-2">Removes the key and login. Subtitle search stops until a key is entered again.</p>
          {/if}
        {/if}
      </div>
    </Item>
  </section>

  <section>
    <h2 class="t-head">Trakt</h2>
    <Item id="trakt-app">
      <div class="stack">
        <p class="t-body ink-2">
          Keeps each adult's watch history in their own Trakt account, and marks here what they watched elsewhere.
        </p>
        <ol class="t-body">
          <li>
            At <a href="https://app.trakt.tv/settings/apps/api/new" target="_blank" rel="noreferrer">app.trakt.tv</a>,
            create an app for your server. Trakt asks for a verified GitHub account to do it.
          </li>
          <li>Enter its client ID below, and the client secret if Trakt provided one.</li>
          <li>Invite other adults to the app on Trakt. Each then connects an account in Settings under Trakt.</li>
        </ol>
        <p class="t-small ink-2">
          What Trakt receives, only for connected profiles: the movie or episode finished and when, and what is playing
          if they turn that on. Never live channels, games, adult titles or a child's viewing. Tallylamp is not endorsed
          or certified by Trakt.
        </p>
        <p class="t-body" role="status">
          {s.trakt.on
            ? s.trakt.people.length
              ? `On. Connected: ${s.trakt.people.join(', ')}.`
              : 'On. No profile is connected yet.'
            : 'Not set up yet.'}
        </p>
        <form onsubmit={saveTrakt}>
          <Field
            label="Client ID"
            autocomplete="off"
            bind:value={() => clientId ?? had.clientId, (v) => (clientId = v === had.clientId ? undefined : v)}
          />
          <Field
            label="Client secret"
            type="password"
            autocomplete="off"
            hint={s.trakt.hasSecret ? 'Saved.' : 'Leave empty if the app has none.'}
            bind:value={secret}
          />
          <div>
            <Button kind="primary" type="submit" disabled={!traktChanged} busy={busy === 'trakt'}>Save</Button>
          </div>
        </form>
        {#if s.trakt.on}
          <div>
            <Button
              kind="quiet"
              onclick={() =>
                sure === 'trakt'
                  ? void doing('trakt', later.dropTraktApp, 'Trakt is off, and every profile is disconnected.').then(
                      (gone) => gone && clearTrakt(),
                    )
                  : (sure = 'trakt')}
            >
              {sure === 'trakt' ? 'Disconnect all profiles and remove Trakt' : 'Turn off Trakt for everyone'}
            </Button>
          </div>
          {#if sure === 'trakt'}
            <p class="t-small ink-2">
              Disconnects every profile and removes the client ID and secret. Watch history stays on Trakt and here.
            </p>
          {/if}
        {/if}
      </div>
    </Item>
  </section>
{/if}

<style>
  .stack,
  section,
  form {
    display: grid;
    gap: var(--s12);
  }
  form {
    max-width: 26rem;
  }
  ol {
    display: grid;
    gap: var(--s4);
    padding-left: var(--s24);
    list-style: decimal;
  }
  .warn {
    color: var(--warn);
  }
</style>
