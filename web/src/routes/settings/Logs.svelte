<script lang="ts">
  import { marks } from '../../lib/api';
  import { textFile } from '../../lib/api/file';
  import { later, laterData, logUrl } from '../../lib/api/later';
  import { remove as takeAway } from '../../lib/api/turns';
  import type { ScreenLog } from '../../lib/api/types';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { Button, IconButton, Sheet, Skeleton } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';

  /** What the app on a device wrote down about itself and left on the server, to read, keep or delete. */
  const logs = laterData.logs();
  const list = $derived((logs.data ?? []).filter((l) => !marks.gone(`log/${l.id}`)));

  /** A log is small: in kilobytes. */
  const weight = (bytes: number) => `${Math.max(1, Math.round(bytes / 1024))} KB`;

  let open = $state(false);
  let reading = $state.raw<ScreenLog>();
  /** Undefined while it is on its way. */
  let text = $state<string>();
  let unread = $state('');
  async function read(l: ScreenLog): Promise<void> {
    reading = l;
    text = undefined;
    unread = '';
    open = true;
    try {
      const got = await textFile(logUrl(l.id));
      if (reading?.id === l.id) text = got;
    } catch (err) {
      console.warn('screen log', err);
      if (reading?.id === l.id) unread = "That log didn't open.";
    }
  }
  const remove = (l: ScreenLog) =>
    takeAway({
      id: `log/${l.id}`,
      say: `Deleting the log from ${l.name}.`,
      send: (o) => later.removeLog(l.id, o),
      stale: ['logs'],
    });
</script>

{#if list.length}
  <ul data-nav="list">
    {#each list as l (l.id)}
      <li>
        <span class="words">
          <span class="t-label cut">{l.name}{l.about ? `: ${l.about}` : ''}</span>
          <span class="t-small ink-2 num">{midway(ago(l.at, clock.minute))}, {weight(l.size)}</span>
        </span>
        <Button size="s" onclick={() => void read(l)}>View log</Button>
        <Button size="s" kind="quiet" href={logUrl(l.id)} download>Download</Button>
        <IconButton icon="trash" label="Delete the log from {l.name}" size="s" onclick={() => remove(l)} />
      </li>
    {/each}
  </ul>
{:else if logs.error}
  <Unread title="Couldn't load the logs" why={logs.error.message} busy={logs.busy} again={() => logs.refresh()} />
{:else if logs.data}
  <p class="t-body ink-2">No logs yet. Send one from the settings of the device that has the problem.</p>
{:else}
  <Skeleton w="60%" />
{/if}

<Sheet bind:open title={reading ? `Log from ${reading.name}` : 'Log'} size="l">
  {#if unread}
    <Unread title="Couldn't load the log" why={unread} again={() => read(reading!)} />
  {:else if text === undefined}
    <Skeleton w="60%" /><Skeleton w="80%" />
  {:else}
    <pre class="t-small" tabindex="-1">{text || 'This log is empty.'}</pre>
  {/if}
</Sheet>

<style>
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8) var(--s12);
    min-height: 3.5rem;
    padding-block: var(--s8);
  }
  .words {
    display: grid;
    flex: 1 1 12rem;
    gap: 0.125rem;
    min-width: 0;
  }
  pre {
    overflow: auto;
    max-height: 60vh;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
