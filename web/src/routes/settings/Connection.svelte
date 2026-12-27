<script lang="ts">
  import { many } from '../../lib/format/words';
  import { ApiError, notices, session, type SourceSettings } from '../../lib/api';
  import { fullDate } from '../../lib/format/time';
  import { count } from '../../lib/format/words';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Button, Field, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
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
  const whole = (): SourceSettings => ({
    url: (v.url ?? '').trim(),
    username: (v.username ?? '').trim(),
    ...(edit.password ? { password: edit.password } : {}),
    ...(v.adminUrl ? { adminUrl: v.adminUrl.trim() } : {}),
    ...(edit.adminKey ? { adminKey: edit.adminKey.trim() } : {}),
    ...(v.tvUsername !== undefined ? { tvUsername: v.tvUsername.trim() } : {}),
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
      result = { ok: true, say: `It works: ${has}.${c.problem ? ` But: ${c.problem}` : ''}` };
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      result = { ok: false, say: err.message };
    } finally {
      busy = undefined;
    }
    return result?.ok;
  }
  /** Saved only after it answered: a typo must not take the house off the air. */
  async function save() {
    if (!(await test())) return;
    busy = 'save';
    if (await house.set({ source: whole() })) {
      edit = {};
      notices.say('Saved. The lists are being read from there now.', { kind: 'good' });
    }
    busy = undefined;
  }
  async function read() {
    busy = 'read';
    try {
      await later.refreshCatalog();
      notices.say('Reading the lists again. You can go on watching.');
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = undefined;
    }
  }
  const admin = $derived(session.features?.engineAdmin);
  /** Where the picture, sound and size of a copy are known from before anybody has played it. */
  const FILES: Record<string, string> = {
    provider: 'Straight from the provider, for every copy. Asking does not use the line.',
    refused:
      "The provider refused this login. It isn't the one above: correct it on the server, and start Tallylamp again. Until then a copy nobody has played shows only what its label says.",
    silent:
      "The provider didn't answer the last time it was asked. It is asked again by itself. Until then a copy nobody has played or looked into shows only what its label says.",
    unasked: "The provider's own login is set. Whether it works is known in a moment.",
    one: "One copy per movie, because the provider's own login is not set. The others show what their label says until they have been played.",
    key: "One copy per movie. The provider's own login is set, but without the Dispatcharr API key it cannot be told which file is which.",
    engine: 'From this server, for every copy. Asking does not use the line.',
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
        Read them again
      </Button>
    </div>
    {#if house.now?.expires}
      <p class="t-label">The TV subscription ends {fullDate(house.now.expires)}.</p>
    {/if}
    {#if house.now?.connections}
      <p class="t-label">The provider allows {many(house.now.connections, 'connection')} on it at once.</p>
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
      <h2 class="t-head">Server</h2>
      <Item id="source" also={saved.files ? '' : 'files'}>
        <div class="fields">
          <Field value={v.url ?? ''} oninput={set('url')} disabled={fixed('url')} label="Address" inputmode="url" />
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
            <p class="t-small ink-2">
              What can't be typed over is set on the server itself, in its environment, and is changed there.
            </p>
          {/if}
        </div>
      </Item>
    </section>
    <section>
      <h2 class="t-head">Sharing the line with a TV app</h2>
      <Item id="tv-login">
        <div class="fields">
          <p class="t-body ink-2">
            With the TV app's own login, Tallylamp steps aside the moment the TV wants the line.
          </p>
          <p class="t-label" role="status">
            {!saved.tvProblem
              ? 'On: the TV gets the line when it asks.'
              : `Off: the TV waits while somebody here has the line. ${saved.tvProblem}`}
          </p>
          <div class="two">
            <Field
              value={v.tvUsername ?? ''}
              oninput={set('tvUsername')}
              disabled={fixed('tvUsername')}
              label="TV app's username"
            />
            <Field
              value={edit.tvPassword ?? ''}
              oninput={set('tvPassword')}
              disabled={fixed('tvPassword')}
              label="TV app's password"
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
            ? 'It works: Tallylamp sees what other apps are watching.'
            : 'Lets Tallylamp see what other apps are watching, so it can offer to join them.'}
        />
      </Item>
    </section>
    <div class="do">
      <Button kind="primary" type="submit" busy={busy === 'save'} disabled={!dirty}>Test and save</Button>
      <Button busy={busy === 'test'} onclick={() => void test()}>Test</Button>
      {#if result}<p class="t-label" role="status">{result.say}</p>{/if}
    </div>
  </form>
  {#if saved.files}
    <section>
      <h2 class="t-head">What is in the files</h2>
      <Item id="files" read>
        <p class="t-body">{FILES[saved.files]}</p>
        {#if saved.files === 'one' || saved.files === 'refused'}
          <p class="t-small ink-2 names">
            It is set on the server, in its environment: <code>TALLYLAMP_PROVIDER_URL</code>,
            <code>TALLYLAMP_PROVIDER_USERNAME</code> and <code>TALLYLAMP_PROVIDER_PASSWORD</code>.
          </p>
        {/if}
      </Item>
    </section>
  {/if}
  {#if admin}
    <section>
      <h2 class="t-head">Everything else about the server</h2>
      <p class="t-body ink-2">Accounts, playlists and stream settings belong to it, and are changed there.</p>
      <div class="do"><Button icon="outside" href={admin} outside>Open its own settings</Button></div>
    </section>
  {/if}
{:else if house.answer.error}
  <p class="t-body">{house.answer.error.message}</p>
{:else}
  <Skeleton w="60%" /><Skeleton w="80%" />
{/if}

<style>
  .status {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s16);
  }
  form {
    display: contents;
  }
  .fields {
    display: grid;
    gap: var(--s16);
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
