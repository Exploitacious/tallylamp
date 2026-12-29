<script lang="ts">
  import { many } from '../../lib/format/words';
  import { ApiError, api, notices, session, type SourceSettings } from '../../lib/api';
  import { fullDate } from '../../lib/format/time';
  import { count } from '../../lib/format/words';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Button, Field, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import Unread from './Unread.svelte';
  import { later } from '../../lib/api/later';

  /**
   * Where everything comes from. Secrets are never sent back to the browser, so an empty box means "as it is". What the
   * server's environment sets is shown and cannot be typed over: it would be back at the next start.
   */
  const saved = $derived(house.now?.source);
  let edit = $state<Partial<SourceSettings>>({});
  const v = $derived({ ...saved, ...edit });
  const dirty = $derived(Object.keys(edit).length > 0);
  let busy = $state<'test' | 'save' | 'read'>();
  let result = $state<{ ok: boolean; say: string }>();

  const set = (k: keyof SourceSettings) => (e: { currentTarget: HTMLInputElement }) => {
    edit = { ...edit, [k]: e.currentTarget.value };
    result = undefined;
  };
  const whole = (s: Partial<SourceSettings> = v): SourceSettings => ({
    url: (s.url ?? '').trim(),
    username: (s.username ?? '').trim(),
    ...(edit.password ? { password: edit.password } : {}),
    ...(s.adminUrl ? { adminUrl: s.adminUrl.trim() } : {}),
    ...(edit.adminKey ? { adminKey: edit.adminKey.trim() } : {}),
    ...(s.tvUsername !== undefined ? { tvUsername: s.tvUsername.trim() } : {}),
    ...(edit.tvPassword ? { tvPassword: edit.tvPassword } : {}),
  });
  async function test() {
    busy = 'test';
    try {
      const c = await later.setupTest(whole());
      const counts = [
        [c.channels, 'channels'],
        [c.films, 'movies'],
        [c.shows, 'shows'],
      ] as const;
      const has = counts.flatMap(([n, what]) => (n ? [`${count(n)} ${what}`] : [])).join(', ');
      result = { ok: true, say: `Connected: ${has}.${c.problem ? ` Problem: ${c.problem}` : ''}` };
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      result = { ok: false, say: err.message };
    } finally {
      busy = undefined;
    }
    return result?.ok;
  }
  /** Saved only after it answered: a typo must not take the television off the air. */
  async function save() {
    if (!(await test())) return;
    busy = 'save';
    try {
      // The connection is saved whole: only what was typed goes over what it is by now, set on whichever screen.
      const now = (await api.house()).source;
      if (await house.set({ source: whole({ ...now, ...edit }) })) {
        edit = {};
        notices.say('Saved. Refreshing channels and movies from there.', { kind: 'good' });
      }
    } catch (err) {
      notices.fail(err);
    }
    busy = undefined;
  }
  async function read() {
    busy = 'read';
    try {
      await later.refreshCatalog();
      notices.say('Refreshing channels and movies. You can keep watching.');
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = undefined;
    }
  }
  const admin = $derived(session.features?.engineAdmin);
  /** Where the video, audio and size of a version are known from before anybody has played it. */
  const FILES: Record<string, string> = {
    provider: 'Tallylamp gets the details of every version from the provider, without starting a stream.',
    refused:
      "The provider rejected the login for media details. It isn't the one above: correct it on the server and restart Tallylamp. Until then, versions nobody has played show only what their label says.",
    silent:
      "The provider didn't answer the last time. It is asked again automatically. Until then, versions nobody has played show only what their label says.",
    unasked: 'Checking the provider login.',
    one: "Media details are known for one version of each movie, because the provider's own login is not set. The others show what their label says until they are played.",
    key: 'Media details are known for one version of each movie. Add the Dispatcharr API key so that Tallylamp can match the other files.',
    engine: 'Your server can check every version without using a streaming connection.',
  };
  const fixed = (k: keyof SourceSettings) => saved?.env?.includes(k) ?? false;
  const secret = (k: keyof SourceSettings, has: boolean | undefined) =>
    fixed(k) ? 'Set on the server' : has ? 'Saved. Type to replace it.' : '';
</script>

<section>
  <Item id="refresh">
    <div class="status">
      <CatalogLine />
      <Button
        size="s"
        icon="refresh"
        busy={busy === 'read' || session.boot?.catalog.state === 'loading'}
        onclick={() => void read()}
      >
        Refresh
      </Button>
    </div>
    {#if house.now?.expires}
      <p class="t-label">Subscription expires {fullDate(house.now.expires)}.</p>
    {/if}
    {#if house.now?.connections}
      <p class="t-label">The provider allows {many(house.now.connections, 'connection')} at once.</p>
    {/if}
  </Item>
</section>

{#if saved}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      if (dirty && !busy) void save();
    }}
  >
    <section>
      <h2 class="t-head">Provider server</h2>
      <Item id="source">
        <div class="fields">
          <Field
            value={v.url ?? ''}
            oninput={set('url')}
            disabled={fixed('url')}
            label="Provider URL"
            inputmode="url"
          />
          <div class="two">
            <Field value={v.username ?? ''} oninput={set('username')} disabled={fixed('username')} label="Username" />
            <Field
              value={edit.password ?? ''}
              oninput={set('password')}
              disabled={fixed('password')}
              label="Password"
              type="password"
              autocomplete="off"
              placeholder={secret('password', true)}
            />
          </div>
          {#if saved.env?.length}
            <p class="t-small ink-2">To change a read-only field, update the server's environment variables.</p>
          {/if}
        </div>
      </Item>
    </section>
    <section>
      <h2 class="t-head">TV app priority</h2>
      <Item id="tv-login">
        <div class="fields">
          <p class="t-body ink-2">
            With the TV app's own Dispatcharr login, Tallylamp stops what plays here when that TV app starts playing.
          </p>
          <p class="t-label" role="status">
            {!saved.tvProblem
              ? 'On. The TV app can take over the connection.'
              : `Off. The TV app waits while something plays here. ${saved.tvProblem}`}
          </p>
          <div class="two">
            <Field
              value={v.tvUsername ?? ''}
              oninput={set('tvUsername')}
              disabled={fixed('tvUsername')}
              label="TV app username"
            />
            <Field
              value={edit.tvPassword ?? ''}
              oninput={set('tvPassword')}
              disabled={fixed('tvPassword')}
              label="TV app password"
              type="password"
              autocomplete="off"
              placeholder={secret('tvPassword', saved.hasTv)}
            />
          </div>
        </div>
      </Item>
      <Item id="key">
        <Field
          value={edit.adminKey ?? ''}
          oninput={set('adminKey')}
          disabled={fixed('adminKey')}
          label="Dispatcharr API key"
          type="password"
          autocomplete="off"
          placeholder={secret('adminKey', saved.hasAdmin)}
          hint={session.features?.engine
            ? 'Connected. Tallylamp can see what other apps are playing.'
            : 'Lets Tallylamp see what other apps are playing and offer to join them.'}
        />
      </Item>
    </section>
    <div class="do">
      <Button kind="primary" type="submit" busy={busy === 'save'} disabled={!dirty}>Test and save</Button>
      <Button busy={busy === 'test'} onclick={() => void test()}>Test connection</Button>
      {#if result}<p class="t-label" role="status">{result.say}</p>{/if}
    </div>
  </form>
  {#if saved.files}
    <section>
      <h2 class="t-head">Media details</h2>
      <Item id="files" read>
        <p class="t-body">{FILES[saved.files]}</p>
        {#if saved.files === 'one' || saved.files === 'refused'}
          <p class="t-small ink-2 names">
            Set it on the server, in its environment: <code>TALLYLAMP_PROVIDER_URL</code>,
            <code>TALLYLAMP_PROVIDER_USERNAME</code> and <code>TALLYLAMP_PROVIDER_PASSWORD</code>.
          </p>
        {/if}
      </Item>
    </section>
  {/if}
  {#if admin}
    <section>
      <h2 class="t-head">Provider server settings</h2>
      <p class="t-body ink-2">Manage accounts, playlists and streams on the provider server.</p>
      <div class="do"><Button icon="outside" href={admin} outside>Open server settings</Button></div>
    </section>
  {/if}
{:else if house.answer.error}
  <Unread why={house.answer.error.message} busy={house.answer.busy} again={() => house.answer.refresh()} />
{:else}
  <Skeleton w="60%" /><Skeleton w="80%" />
{/if}

<style>
  /* The button keeps its words whole: it goes below when the counts need the room. */
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s8) var(--s16);
  }
  .status > :global(.button) {
    flex: none;
  }
  .status {
    margin-bottom: var(--s8);
  }
  form {
    display: contents;
  }
  .fields {
    display: grid;
    gap: var(--s16);
  }
  /* The key is a field of its own item, and keeps the distance the fields above it have. */
  section > :global([data-setting='key']) {
    margin-top: var(--s12);
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
    align-items: start;
    gap: var(--s16);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8);
  }
  .do p {
    margin-left: var(--s8);
  }
  .names {
    margin-top: var(--s8);
    overflow-wrap: anywhere;
  }
</style>
