<script lang="ts">
  import { house, invalidate, notices, type model } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { span } from '../../lib/format/time';
  import { Button, Icon, Progress } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /** Where the video is: saved on the server, on its way, or still at the provider, and what a press on play would meet. */
  interface Props {
    /** What would be brought in: the film, or the next episode. */
    key: string;
    /** The page it belongs to. */
    title: string;
    /** "Save to server", "Save S2 E5 to server". */
    name: string;
    here: boolean;
    /** It is the copy that will play, and not another one. */
    plays?: boolean;
    source?: string | undefined;
    /** What the page says of it: null when nothing is coming in, left out where a page cannot say. */
    status?: model.FilmStatus | null | undefined;
  }
  let { key, title, name, here, plays = true, source, status }: Props = $props();

  const live = $derived(house.line.fetch?.card.key === key ? house.line.fetch : undefined);
  /** What the answer to the press said, until the page has been read again or the line itself says better. */
  let asked = $state.raw<model.FilmStatus>();
  const known = $derived(asked ?? status);
  const coming = $derived(
    here
      ? undefined
      : live
        ? { part: live.part, eta: live.eta ?? 0 }
        : known?.fetching
          ? { part: known.total ? known.have / known.total : 0, eta: Math.round(Date.parse(known.eta) / 1000) || 0 }
          : undefined,
  );
  const waiting = $derived(!live && known?.fetching && known.waiting === 'line');
  let busy = $state(false);

  // It was coming in and now it is not: it is here, or it stopped. The page knows which.
  let was = false;
  $effect(() => {
    if (live) was = true;
    else if (was) {
      was = false;
      asked = undefined;
      invalidate(`title/${title}`);
    }
  });

  async function bring() {
    busy = true;
    try {
      const answer = await later.fetchTitle(key, source);
      asked = answer;
      // A film's page says how far it is, also once another device has stopped it. Of a show's episode it says nothing.
      void invalidate(`title/${title}`).then(() => {
        if (status !== undefined && asked === answer) asked = undefined;
      });
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  async function leave() {
    busy = true;
    try {
      await later.leaveTitle(key);
      asked = undefined;
      was = false;
      invalidate(`title/${title}`);
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  /** Honest about what a press on play would meet. */
  const taken = $derived(
    house.line.state === 'busy' && !house.line.mine && house.line.card?.key !== key && !coming
      ? `${house.line.say.replace(/\.$/, '')}, so you'll be asked before this starts.`
      : '',
  );
</script>

{#if here}
  <p class="state t-label">
    <Icon name="inHouse" size={1.25} />{plays
      ? 'Saved on server. Plays without using your provider connection.'
      : 'Another version is saved on server. It plays when your provider connection is in use.'}
  </p>
{:else if coming}
  <div class="coming">
    <div class="how">
      <p class="t-label num" role="status">
        {waiting ? 'Waiting for the provider connection' : `Saving to server, ${Math.round(coming.part * 100)}%`}
      </p>
      <Progress value={coming.part} label="Saving progress" />
      <p class="t-small ink-2 num">
        {known?.short
          ? 'Not enough server storage for all of it, so it saves as you watch.'
          : coming.eta > clock.minute + 5
            ? `About ${span(coming.eta - clock.minute)} more. You can start watching now.`
            : 'You can start watching now.'}
      </p>
    </div>
    <Button size="s" {busy} onclick={leave}>Stop saving</Button>
  </div>
{:else}
  <Button kind="quiet" icon="fetch" {busy} onclick={bring}>{name}</Button>
{/if}
{#if known?.waiting === 'disk' && !here && !coming}
  <p class="taken t-small ink-2">Not enough server storage. Delete recordings to free up space.</p>
{/if}
{#if taken && !here}<p class="taken t-small ink-2">{taken}</p>{/if}

<style>
  .state {
    display: flex;
    align-items: center;
    gap: var(--s8);
    min-height: var(--control);
  }
  .coming {
    display: flex;
    align-items: center;
    gap: var(--s16);
    width: 26rem;
    max-width: 100%;
    min-height: var(--control);
  }
  .how {
    display: grid;
    flex: 1;
    gap: 0.375rem;
  }
  .taken {
    flex-basis: 100%;
  }
</style>
