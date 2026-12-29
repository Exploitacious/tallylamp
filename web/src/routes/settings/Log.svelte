<script lang="ts">
  import { invalidate, notices, session, type LineEntry } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { clockTime, dayName, span } from '../../lib/format/time';
  import { look } from '../../lib/look.svelte';
  import { Button, EmptyState, Skeleton } from '../../lib/ui';
  import { folded } from './log';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';
  import { later, laterData } from '../../lib/api/later';

  /** What streamed, by day. It settles arguments between adults, and is no record of what a child does. */
  const log = laterData.lineLog();
  let older = $state.raw<LineEntry[]>([]);
  let from = $state<number>();
  let busy = $state(false);
  const more = $derived(from === undefined ? log.data?.more : from || undefined);
  const days = $derived.by(() => {
    const out: { name: string; list: ReturnType<typeof folded> }[] = [];
    for (const e of folded([...(log.data?.entries ?? []), ...older])) {
      const name = dayName(e.at, clock.minute);
      if (out.at(-1)?.name !== name) out.push({ name, list: [] });
      out.at(-1)!.list.push(e);
    }
    return out;
  });
  const h24 = $derived(session.prefs.clock24);
  const who = (e: LineEntry) => (e.who && e.where ? `${e.who}, on ${e.where}` : e.who || e.where || 'Your server');

  async function earlier() {
    busy = true;
    try {
      const next = await later.lineLog(more);
      older = [...older, ...next.entries];
      from = next.more ?? 0;
    } catch (err) {
      notices.fail(err);
    } finally {
      busy = false;
    }
  }
  let sure = $state(false);
  async function clear() {
    sure = false;
    try {
      await later.clearLog();
      older = [];
      from = undefined;
      invalidate('line/log');
      notices.say('Activity log cleared.', { kind: 'good' });
    } catch (err) {
      notices.fail(err);
    }
  }
</script>

<Item id="log" title="Streaming activity">
  <p class="t-body ink-2">
    Tallylamp plays one stream from your provider at a time. These are the last 30 days: who watched, what played and
    why it ended. Only adults see this, and a child's entries don't say which child.
  </p>
  {#if days.length}
    {#if sure}<p class="t-small ink-2">Clearing deletes the whole log. This can't be undone.</p>{/if}
    <div class="clear">
      {#if sure}
        <Button onclick={() => void clear()}>Clear log</Button>
        <Button kind="quiet" onclick={() => (sure = false)}>Cancel</Button>
      {:else}<Button icon="trash" onclick={() => (sure = true)}>Clear log</Button>{/if}
    </div>
  {/if}
</Item>
{#each days as d (d.name)}
  <section>
    <h2 class="t-head">{d.name}</h2>
    <ol>
      {#each d.list as e (e.id)}
        <li tabindex="-1" data-item={look.remote ? '' : undefined}>
          <span class="t-label num at">{clockTime(e.at, h24)}</span>
          <span class="words">
            <span class="t-label">{e.what}{e.also ? ` and ${e.also} more, briefly` : ''}</span>
            <span class="t-small ink-2 num">
              {who(e)}{e.until ? `, for ${span(e.until - e.at)}` : ', still streaming'}{e.why ? `. ${e.why}` : ''}
            </span>
          </span>
        </li>
      {/each}
    </ol>
  </section>
{:else}
  {#if log.data}<EmptyState small title="No streaming activity yet" say="Streams appear here once something plays." />
  {:else if log.error}
    <Unread title="Couldn't load the log" why={log.error.message} busy={log.busy} again={() => log.refresh()} />
  {:else}<Skeleton w="50%" /><Skeleton w="70%" /><Skeleton w="60%" />{/if}
{/each}
{#if more}<Button {busy} onclick={() => void earlier()}>Load earlier activity</Button>{/if}

<style>
  .clear {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
    margin-top: var(--s12);
  }
  li {
    display: flex;
    gap: var(--s16);
    padding: 0.625rem 0;
    box-shadow: 0 1px var(--line-1);
  }
  .at {
    flex: none;
    width: 5.25em; /* "12:30 AM" at whatever size a time has here */
    white-space: nowrap;
    color: var(--ink-2);
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  /* Large text on a phone: the time stands over what happened. */
  @media (max-width: 18rem) {
    li {
      flex-direction: column;
      gap: 0.125rem;
    }
  }
</style>
