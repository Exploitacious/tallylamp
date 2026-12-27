<script lang="ts">
  import { ApiError, notices, session, type Trakt } from '../../lib/api';
  import { later } from '../../lib/api/later';
  import { clock } from '../../lib/clock.svelte';
  import { ago } from '../../lib/format/time';
  import { Button, Skeleton, Switch } from '../../lib/ui';
  import { router } from '../../router';
  import Item from './Item.svelte';

  /** One person's own Trakt account: a code to type there, what to tell, what to bring in. */
  let t = $state.raw<Trakt>();
  let busy = $state(false);
  let sure = $state(false);
  $effect(() => void later.trakt().then((v) => (t = v), notices.fail));
  // While a code waits for somebody, ask whether it was typed.
  $effect(() => {
    if (!t?.code) return;
    const again = setInterval(() => void later.trakt().then((v) => (t = v), notices.fail), 3000);
    return () => clearInterval(again);
  });

  async function doing(run: () => Promise<Trakt | void>) {
    busy = true;
    sure = false;
    try {
      t = (await run()) ?? (await later.trakt());
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      notices.fail(err);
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
          : 'Disconnected here. Trakt could not be told: remove the app on your account there.',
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
      {#if !t}
        <Skeleton kind="text" w="14rem" />
      {:else if !t.available}
        <p class="t-body ink-2">
          Trakt isn't set up for this house.
          <a href={router.href('settings', { section: 'online' })}>A grown-up can add it under Online services.</a>
        </p>
      {:else if t.code}
        <p class="t-body">On a phone or a computer, open <strong>{t.code.url}</strong> and type this code:</p>
        <p class="t-display num" role="status">{t.code.code}</p>
        <div><Button kind="quiet" {busy} onclick={() => void doing(later.cancelTrakt)}>Cancel</Button></div>
      {:else if !t.connected}
        <p class="t-body ink-2">
          {session.profile?.name}'s own account. What you finish here is added to your Trakt history, and what you
          watched elsewhere is ticked here. Nothing here is ever unticked by it.
        </p>
        <p class="t-small ink-2">
          Trakt is told which movie or episode you finished and when. Never live channels, games or titles for adults.
        </p>
        {#if t.problem}<p class="t-body warn" role="alert">{t.problem}</p>{/if}
        <div><Button kind="primary" {busy} onclick={() => void doing(later.connectTrakt)}>Connect Trakt</Button></div>
      {:else}
        <p class="t-body" role="status">
          Connected{t.name ? ` as ${t.name}` : ''}.
          {#if t.synced}Checked {ago(t.synced, clock.minute)}.{/if}
          {#if t.waiting}{t.waiting === 1 ? '1 title waits' : `${t.waiting} titles wait`} to be sent.{/if}
        </p>
        {#if t.unknown}
          <p class="t-small ink-2">
            Trakt doesn't know {t.unknown === 1 ? '1 title' : `${t.unknown} titles`} you finished. Each is tried once a day
            for a week, then left out.
          </p>
        {/if}
        {#if t.problem}<p class="t-body warn" role="alert">{t.problem}</p>{/if}
        <Switch
          checked={!!t.playing}
          label="Show what I'm watching now"
          note="Trakt is told when a movie or episode plays or pauses."
          onchange={(playing) => void doing(() => later.saveTrakt({ playing }))}
        />
        <Switch
          checked={!!t.watchlist}
          label="Bring in my watchlist"
          note="Titles on your Trakt watchlist that are in the lists here are added to your watchlist."
          onchange={(watchlist) => void doing(() => later.saveTrakt({ watchlist }))}
        />
        <div class="row">
          <Button {busy} icon="refresh" onclick={() => void sync()}>Sync now</Button>
          <Button kind="quiet" onclick={() => (sure ? void disconnect() : (sure = true))}>
            {sure ? 'Disconnect now' : 'Disconnect'}
          </Button>
        </div>
        {#if sure}<p class="t-small ink-2">What is on Trakt and what is ticked here both stay.</p>{/if}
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
