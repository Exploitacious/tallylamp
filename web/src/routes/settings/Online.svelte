<script lang="ts">
  import { ApiError, notices, type Services } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { Button, Field, Skeleton, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';
  import TraktAccount from './TraktAccount.svelte';

  /**
   * The house's own keys for the two services on the internet it can use, both off until one is entered. Settings, Trakt
   * is here too: one person's own account.
   */
  const own = router.match?.params.section === 'trakt';
  let s = $state.raw<Services>();
  let busy = $state('');
  let key = $state('');
  let username = $state('');
  let password = $state('');
  let clientId = $state('');
  let secret = $state('');
  let sure = $state('');

  const take = (v: Services) => {
    s = v;
    username = v.subtitles.username ?? '';
    clientId = v.trakt.clientId ?? '';
    key = password = secret = '';
  };
  $effect(() => {
    if (!own) void later.services().then(take, notices.fail);
  });

  async function doing(what: string, run: () => Promise<Services>, done?: string) {
    busy = what;
    sure = '';
    try {
      take(await run());
      if (done) notices.say(done, { kind: 'good' });
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
    } finally {
      busy = '';
    }
  }
  function saveOnline(e: SubmitEvent) {
    e.preventDefault();
    const user = username.trim();
    void doing('online', () =>
      later.saveOpenSubtitles({
        ...(key.trim() ? { key: key.trim() } : {}),
        ...(user ? { username: user } : s?.subtitles.username ? { signOut: true } : {}),
        ...(password ? { password } : {}),
      }),
    );
  }
  function saveTrakt(e: SubmitEvent) {
    e.preventDefault();
    void doing(
      'trakt',
      () =>
        later.saveTraktApp({ clientId: clientId.trim(), ...(secret.trim() ? { clientSecret: secret.trim() } : {}) }),
      'Saved. Each grown-up connects their own account under Settings, Trakt.',
    );
  }
  const left = $derived(
    s?.subtitles.left === undefined
      ? ''
      : `${s.subtitles.left}${s.subtitles.allowed ? ` of ${s.subtitles.allowed}` : ''} downloads left today.`,
  );
</script>

{#if own}
  <TraktAccount />
{:else if !s}
  <Skeleton kind="text" w="14rem" />
{:else}
  <section>
    <h2 class="t-head">OpenSubtitles</h2>
    <Item id="opensubtitles">
      <div class="stack">
        <p class="t-body ink-2">
          Subtitles for movies and episodes, searched from the title or the player. Make an account at opensubtitles.com
          and an API key there, under API consumers.
        </p>
        <p class="t-small ink-2">
          What leaves the house, only when somebody searches: the title's number or name, the season and episode, the
          languages, and a fingerprint of the file when it is here, to opensubtitles.com with the key and login. Nothing
          about who watches.
        </p>
        <p class="t-body" role="status">{s.subtitles.on ? `On. ${left}` : 'Off.'}</p>
        {#if s.subtitles.problem}<p class="t-body warn" role="alert">{s.subtitles.problem}</p>{/if}
        <form onsubmit={saveOnline}>
          <Field
            label="API key"
            type="password"
            autocomplete="off"
            hint={s.subtitles.hasKey ? 'One is kept. Type a new one to change it.' : undefined}
            bind:value={key}
          />
          <Field label="User name" autocomplete="off" bind:value={username} />
          <Field
            label="Password"
            type="password"
            autocomplete="new-password"
            hint={s.subtitles.hasPassword
              ? 'One is kept.'
              : 'Without a login the house gets 5 downloads a day instead of 20.'}
            bind:value={password}
          />
          <div><Button kind="primary" type="submit" busy={busy === 'online'}>Save and try it</Button></div>
        </form>
        {#if s.subtitles.on}
          <Switch
            checked={!!s.subtitles.auto}
            label="Fetch in my language when there is none"
            note="When a grown-up starts a movie or episode without subtitles in their language, one is fetched. It uses a download of the day."
            onchange={(auto) => void doing('auto', () => later.saveOpenSubtitles({ auto }))}
          />
          <div>
            <Button
              kind="quiet"
              onclick={() =>
                sure === 'online'
                  ? void doing('online', later.dropOpenSubtitles, 'The key and login are forgotten.')
                  : (sure = 'online')}
            >
              {sure === 'online' ? 'Forget them now' : 'Forget the key and login'}
            </Button>
          </div>
        {/if}
      </div>
    </Item>
  </section>

  <section>
    <h2 class="t-head">Trakt</h2>
    <Item id="trakt-app">
      <div class="stack">
        <p class="t-body ink-2">
          Keeps what each grown-up watched in their Trakt account, and ticks here what they watched elsewhere.
        </p>
        <ol class="t-body">
          <li>
            At <a href="https://app.trakt.tv/settings/apps/api/new" target="_blank" rel="noreferrer">app.trakt.tv</a>,
            create an app for this house. Trakt asks for a verified GitHub account to do it.
          </li>
          <li>Paste its client ID below, and the client secret if Trakt gave it one.</li>
          <li>
            Invite the others in the house to the app at Trakt. Each then connects their own account under Settings,
            Trakt.
          </li>
        </ol>
        <p class="t-small ink-2">
          What leaves the house, only for who connected: which movie or episode they finished and when, by its number,
          and what plays now if they ask for that. Never live channels, games, titles for adults or a child's viewing.
          Tallylamp uses Trakt but is not endorsed or certified by Trakt.
        </p>
        <p class="t-body" role="status">
          {s.trakt.on
            ? s.trakt.people.length
              ? `On. Connected: ${s.trakt.people.join(', ')}.`
              : 'On. Nobody has connected yet.'
            : 'Off.'}
        </p>
        <form onsubmit={saveTrakt}>
          <Field label="Client ID" autocomplete="off" bind:value={clientId} />
          <Field
            label="Client secret"
            type="password"
            autocomplete="off"
            hint={s.trakt.hasSecret ? 'One is kept.' : 'Leave empty if the app has none.'}
            bind:value={secret}
          />
          <div>
            <Button kind="primary" type="submit" disabled={!clientId.trim()} busy={busy === 'trakt'}>Save</Button>
          </div>
        </form>
        {#if s.trakt.on}
          <div>
            <Button
              kind="quiet"
              onclick={() =>
                sure === 'trakt'
                  ? void doing('trakt', later.dropTraktApp, 'Trakt is off, and everybody is disconnected.')
                  : (sure = 'trakt')}
            >
              {sure === 'trakt' ? 'Disconnect everybody and forget it' : 'Turn Trakt off'}
            </Button>
          </div>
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
