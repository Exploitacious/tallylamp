<script lang="ts">
  import { many } from '../../lib/format/words';
  import { ApiError, api, notices, session, type SourceSettings } from '../../lib/api';
  import { shortDate } from '../../lib/format/time';
  import { count } from '../../lib/format/words';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Button, Field, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';
  import { later } from '../../lib/api/later';

  /**
   * Where everything comes from. Secrets are never sent back to the browser, so an empty box means "as it is". What the
   * server's environment sets is shown and cannot be typed over: it would be back at the next start.
   */
  const saved = $derived(house.now?.source);
  let edit = $state<Partial<SourceSettings>>({});
  const v = $derived({ ...saved, ...edit });
  /** What was typed and differs from what is saved. The server never sends a secret, so any typed one differs. */
  const changes = $derived(
    Object.fromEntries(
      Object.entries(edit).filter(([k, x]) => String(x).trim() !== (saved?.[k as keyof SourceSettings] ?? '')),
    ),
  );
  const dirty = $derived(Object.keys(changes).length > 0);
  let busy = $state<'test' | 'save' | 'read'>();
  let result = $state<{ ok: boolean; say: string }>();

  const set = (k: keyof SourceSettings) => (e: { currentTarget: HTMLInputElement }) => {
    const { [k]: _, ...others } = edit;
    const typed = e.currentTarget.value;
    // Typed back to what is saved: it follows the server again.
    edit = typed === (saved?.[k] ?? '') ? others : { ...others, [k]: typed };
    result = undefined;
  };
  const whole = (s: Partial<SourceSettings>): SourceSettings => ({
    url: (s.url ?? '').trim(),
    username: (s.username ?? '').trim(),
    ...(s.password ? { password: s.password } : {}),
    ...(s.adminUrl ? { adminUrl: s.adminUrl.trim() } : {}),
    ...(s.adminKey ? { adminKey: s.adminKey.trim() } : {}),
    ...(s.tvUsername !== undefined ? { tvUsername: s.tvUsername.trim() } : {}),
    ...(s.tvPassword ? { tvPassword: s.tvPassword } : {}),
  });
  /** Whether the provider answers to exactly this. */
  async function check(source: SourceSettings): Promise<boolean> {
    try {
      const c = await later.setupTest(source);
      const counts = [
        [c.channels, 'channels'],
        [c.films, 'movies'],
        [c.shows, 'shows'],
      ] as const;
      const has = counts.flatMap(([n, what]) => (n ? [`${count(n)} ${what}`] : [])).join(', ');
      result = { ok: true, say: `Connected: ${has}.${c.problem ? ` Problem: ${c.problem}` : ''}` };
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      result = { ok: false, say: err.message };
      return false;
    }
  }
  async function test() {
    busy = 'test';
    const typed = edit;
    try {
      await check(whole(v));
      // What was typed during the test was not tested.
      if (typed !== edit) result = undefined;
    } finally {
      busy = undefined;
    }
  }
  /**
   * Saved only after it answered: a typo must not take the television off the air. The connection is saved whole, so only
   * what was typed goes over what it is by now, set on whichever screen. That is read again after each test: what is saved
   * is what was tested, also when a field changed meanwhile, here or elsewhere.
   */
  async function save() {
    busy = 'save';
    try {
      let tested = '';
      // Typed back to what is saved while it was tested: there is nothing to write anymore.
      while (dirty) {
        const now = (await api.house()).source;
        const source = whole({ ...now, ...changes });
        if (JSON.stringify(source) === tested) {
          const typed = edit;
          if (await house.set({ source })) {
            if (typed === edit) edit = {};
            notices.say('Saved. Refreshing channels and movies from there.', { kind: 'good' });
          }
          return;
        }
        if (!(await check(source))) return;
        tested = JSON.stringify(source);
      }
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = undefined;
    }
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
      <!-- The day with its year: this can be far off. -->
      <p class="t-label">
        Subscription expires {shortDate(house.now.expires).slice(4)}, {new Date(
          house.now.expires * 1000,
        ).getFullYear()}.
      </p>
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
      <Button busy={busy === 'test'} onclick={() => !busy && void test()}>Test connection</Button>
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
