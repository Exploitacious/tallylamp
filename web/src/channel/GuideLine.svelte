<script lang="ts">
  import { invalidate, notices, session, type ChannelDetail, type GuideOption } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { dayName, midway } from '../lib/format/time';
  import { Button, EmptyState, Field, Pending, Sheet, Skeleton } from '../lib/ui';
  import { later, laterData } from '../lib/api/later';
  import Unread from '../lib/ui/Unread.svelte';

  /** Where a channel's listings come from beside the provider, and the way to say that it is wrong. */
  interface Props {
    c: ChannelDetail;
  }
  let { c }: Props = $props();
  const adult = $derived(!session.kid);
  const guide = $derived(c.guide);
  const reason = $derived.by(() => {
    if (!guide) return '';
    if (guide.why === 'chosen') return 'Someone in your household chose it.';
    if (guide.compared >= 3 && guide.agree >= 50) return "It matches the provider's own listings.";
    return guide.why === 'call' ? 'It has the same call sign.' : 'It has the same name.';
  });

  let open = $state(false);
  let words = $state('');
  let q = $state('');
  let busy = $state(false);
  $effect(() => {
    const next = words.trim();
    const wait = setTimeout(() => (q = next), 150);
    return () => clearTimeout(wait);
  });
  $effect(() => {
    if (!open) words = q = '';
  });
  const answer = $derived(open ? laterData.guideOptions(c.card.key, q) : undefined);
  const found = $derived(answer?.data ?? []);
  const isIt = (o: GuideOption) => o.guide === guide?.guide && o.id === guide.id;

  const pending = new Pending();
  const choose = (to: GuideOption | null | undefined, said: string) => !busy && pending.track(send(to, said));
  async function send(to: GuideOption | null | undefined, said: string): Promise<boolean> {
    busy = true;
    try {
      await later.chooseGuide(c.card.key, to && { guide: to.guide, id: to.id });
      notices.say(said, { kind: 'good' });
      open = false;
      // The server matches everything again; it is done in a moment.
      setTimeout(() => invalidate('channel', 'guide', 'program', 'guide-options'), 4000);
      return true;
    } catch (err) {
      notices.fail(err);
      return false;
    } finally {
      busy = false;
    }
  }
</script>

{#if guide || adult}
  <section class="line">
    <h3 class="t-label">Listings</h3>
    <p class="t-small ink-2">
      {#if guide}
        From “{guide.channel}”{guide.until ? `, until ${midway(dayName(guide.until, clock.minute))}` : ''}.
        {reason}
        {#if guide.shift}Shifted by {Math.abs(guide.shift / 3600) === 1
            ? '1 hour'
            : `${Math.abs(guide.shift / 3600)} hours`} because this is a feed for another time zone.{/if}
      {:else}
        Only the provider's listings.
      {/if}
    </p>
    {#if adult}
      <div><Button kind="quiet" size="s" icon="guide" onclick={() => (open = true)}>Change listings</Button></div>
    {/if}
  </section>
{/if}

<Sheet bind:open title={`Listings for ${c.card.title}`} size="s" settle={pending.settle}>
  <div class="all">
    <Field
      bind:value={words}
      label="Channel in a program guide"
      quiet
      icon="search"
      placeholder="Search program guides"
      clear
      data-autofocus
    />
    {#if found.length}
      <div class="list" data-nav="list">
        {#each found as o (`${o.guide}/${o.id}`)}
          <button
            type="button"
            class="one"
            aria-pressed={isIt(o)}
            disabled={busy}
            onclick={() => void choose(o, `${c.card.title} now uses listings from ${o.channel}.`)}
          >
            <span class="t-label cut">{o.channel}</span>
            <span class="t-small ink-2 cut">{o.from}{isIt(o) ? ', in use' : ''}</span>
          </button>
        {/each}
      </div>
    {:else if answer?.error}
      <Unread
        title="Couldn't search the program guides"
        why={answer.error.message}
        busy={answer.busy}
        again={() => answer.refresh()}
      />
    {:else if answer?.data}
      <EmptyState
        small
        title={q ? 'No matching channel in any guide' : 'No guide lists a channel with this name'}
        say={q ? 'Try part of the name.' : 'Search for it, or add a program guide in Settings.'}
      />
    {:else}
      <Skeleton w="70%" /><Skeleton w="50%" />
    {/if}
  </div>
  {#snippet actions()}
    <Button disabled={busy} onclick={() => void choose(undefined, 'Listings are matched automatically again.')}>
      Match automatically
    </Button>
    <Button disabled={busy} onclick={() => void choose(null, `${c.card.title} uses the provider's listings.`)}>
      Use provider listings
    </Button>
  {/snippet}
</Sheet>

<style>
  .line {
    display: grid;
    gap: var(--s4);
    margin-top: var(--s24);
  }
  .all {
    display: grid;
    gap: var(--s12);
  }
  .list {
    display: grid;
  }
  .one {
    display: grid;
    gap: 0.125rem;
    min-height: 2.75rem;
    padding: var(--s8);
    text-align: start;
    border-radius: var(--round);
  }
  .one:hover,
  .one[aria-pressed='true'] {
    background: var(--glass-3);
  }
</style>
