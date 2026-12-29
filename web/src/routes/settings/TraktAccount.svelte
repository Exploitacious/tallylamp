<script lang="ts">
  import { ApiError, notices, session, type Trakt } from '../../lib/api';
  import { later, laterData } from '../../lib/api/later';
  import { clock } from '../../lib/clock.svelte';
  import { ago } from '../../lib/format/time';
  import { Button, Skeleton, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import { shows } from './facts.svelte';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';

  /** One profile's own Trakt account: a code to type there, what to send, what to bring in. */
  let t = $state.raw<Trakt>();
  let busy = $state(false);
  let sure = $state(false);
  let unread = $state('');
  const read = () => {
    unread = '';
    return later.trakt().then(
      (v) => (t = v),
      (e: Error) => (unread = e.message),
    );
  };
  $effect(() => void read());
  // The search of Settings offers the switches of an account while there is one, and reads the same answer.
  $effect(() => {
    if (t) laterData.trakt().put(t);
  });
  // While a code waits for somebody, ask whether it was typed.
  $effect(() => {
    if (!t?.code) return;
    const again = setInterval(() => void later.trakt().then((v) => (t = v), notices.fail), 3000);
    return () => clearInterval(again);
  });

  async function doing(run: () => Promise<Trakt | void>): Promise<boolean> {
    busy = true;
    sure = false;
    try {
      t = (await run()) ?? (await later.trakt());
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
  const disconnect = () =>
    doing(async () => {
      const gone = await later.dropTrakt();
      notices.say(
        gone.revoked
          ? 'Disconnected.'
          : "Disconnected here. Trakt couldn't be reached, so remove the app from your Trakt account there.",
        { kind: gone.revoked ? 'good' : 'warn' },
      );
    });
  const sync = () =>
    doing(async () => {
      await later.syncTrakt();
      await new Promise((r) => setTimeout(r, 2000));
    });
</script>

<section>
  <Item id="trakt-account">
    <div class="stack">
      {#if unread}
        <Unread why={unread} again={read} />
      {:else if !t}
        <Skeleton kind="text" w="14rem" />
      {:else if !t.available}
        <p class="t-body ink-2">
          Trakt isn't set up yet. <a href={router.href('settings', { section: 'online' })}>
            Set it up in Online services.
          </a>
        </p>
      {:else if t.code}
        <p class="t-body">To connect, open <strong>{t.code.url}</strong> on a phone or computer and enter this code.</p>
        <p class="t-display num" role="status">{t.code.code}</p>
        <div><Button kind="quiet" {busy} onclick={() => void doing(later.cancelTrakt)}>Cancel</Button></div>
      {:else if !t.connected}
        <p class="t-body ink-2">
          {session.profile?.name}'s own account. What you finish here is added to your Trakt history, and what you
          watched elsewhere is marked as watched here. Nothing here is ever marked as not watched.
        </p>
        <p class="t-small ink-2">
          Trakt receives the movie or episode you finished, and when. Live channels, games and adult titles are never
          sent.
        </p>
        {#if t.problem}<p class="t-body warn" role="alert">{t.problem}</p>{/if}
        <div><Button kind="primary" {busy} onclick={() => void doing(later.connectTrakt)}>Connect Trakt</Button></div>
      {:else}
        <p class="t-body" role="status">
          Connected{t.name ? ` as ${t.name}` : ''}.
          {#if t.synced}Checked {ago(t.synced, clock.minute)}.{/if}
          {#if t.waiting}{t.waiting === 1 ? '1 title' : `${t.waiting} titles`} pending sync.{/if}
        </p>
        {#if t.unknown}
          <p class="t-small ink-2">
            Trakt couldn't match {t.unknown === 1 ? '1 title' : `${t.unknown} titles`} you finished. Tallylamp tries again
            daily for a week.
          </p>
        {/if}
        {#if t.problem}<p class="t-body warn" role="alert">{t.problem}</p>{/if}
        {#if shows('trakt-playing')}
          <Item id="trakt-playing">
            <Switch
              checked={!!t.playing}
              label="Share current playback"
              note="Tells Trakt when you play or pause a movie or episode."
              save={(playing) => doing(() => later.saveTrakt({ playing }))}
            />
          </Item>
        {/if}
        {#if shows('trakt-watchlist')}
          <Item id="trakt-watchlist">
            <Switch
              checked={!!t.watchlist}
              label="Import my Trakt watchlist"
              note="Adds the titles on it that are available here to your Tallylamp watchlist."
              save={(watchlist) => doing(() => later.saveTrakt({ watchlist }))}
            />
          </Item>
        {/if}
        <div class="row">
          <Button {busy} icon="refresh" onclick={() => void sync()}>Sync now</Button>
          <Button kind="quiet" onclick={() => (sure ? void disconnect() : (sure = true))}>
            {sure ? 'Confirm disconnect' : 'Disconnect'}
          </Button>
        </div>
        {#if sure}<p class="t-small ink-2">
            Disconnecting stops sync. Your watch history stays on Trakt and here.
          </p>{/if}
      {/if}
    </div>
  </Item>
</section>

<style>
  .stack {
    display: grid;
    gap: var(--s12);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .warn {
    color: var(--warn);
  }
</style>
