<script lang="ts">
  import { invalidate, notices, session, type ChannelDetail, type GuideOption } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { dayName, within } from '../lib/format/time';
  import { Button, EmptyState, Field, Sheet, Skeleton } from '../lib/ui';
  import { later, laterData } from '../lib/api/later';

  /** Where a channel's listings come from beside the provider, and the way to say that it is wrong. */
  interface Props {
    c: ChannelDetail;
  }
  let { c }: Props = $props();
  const adult = $derived(!session.kid);
  const guide = $derived(c.guide);
  const reason = $derived.by(() => {
    if (!guide) return '';
    if (guide.why === 'chosen') return 'Somebody here chose it.';
    if (guide.compared >= 3 && guide.agree >= 50) return "It shows the same as the provider's own listings.";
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

  async function choose(to: GuideOption | null | undefined, said: string) {
    if (busy) return;
    busy = true;
    try {
      await later.chooseGuide(c.card.key, to && { guide: to.guide, id: to.id });
      notices.say(said, { kind: 'good' });
      open = false;
      // The server matches everything again; it is done in a moment.
      setTimeout(() => invalidate('channel', 'guide', 'program', 'guide-options'), 4000);
    } catch (err) {
      notices.fail(err);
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
        From "{guide.channel}"{guide.until ? `, until ${within(dayName(guide.until, clock.minute))}` : ''}.
        {reason}
        {#if guide.shift}Moved by {Math.abs(guide.shift / 3600)} h: this is another coast's feed.{/if}
      {:else}
        From the provider only.
      {/if}
    </p>
    {#if adult}
      <div><Button kind="quiet" size="s" icon="guide" onclick={() => (open = true)}>Not right?</Button></div>
    {/if}
  </section>
{/if}

<Sheet bind:open title={`Listings for ${c.card.title}`} size="s">
  <div class="all">
    <Field
      bind:value={words}
      label="Channel in a guide"
      quiet
      icon="search"
      placeholder="Search the guides"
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
            onclick={() => void choose(o, `${c.card.title} follows ${o.channel} now.`)}
          >
            <span class="t-label cut">{o.channel}</span>
            <span class="t-small ink-2 cut">{o.from}{isIt(o) ? ', this one now' : ''}</span>
          </button>
        {/each}
      </div>
    {:else if answer?.error}
      <EmptyState small title="The guides can't be searched" say={answer.error.message} />
    {:else if answer?.data}
      <EmptyState
        small
        title={q ? 'No guide has a channel like that' : 'No guide has it by its name'}
        say={q ? 'Try a shorter piece of its name.' : 'Search for it, or add a guide in Settings.'}
      />
    {:else}
      <Skeleton w="70%" /><Skeleton w="50%" />
    {/if}
  </div>
  {#snippet actions()}
    <Button disabled={busy} onclick={() => void choose(undefined, 'Found by itself again.')}>Find it by itself</Button>
    <Button disabled={busy} onclick={() => void choose(null, `${c.card.title} uses the provider's listings.`)}>
      None of them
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
