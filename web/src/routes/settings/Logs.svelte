<script lang="ts">
  import { marks, notices, ApiError } from '../../lib/api';
  import { later, laterData, logUrl } from '../../lib/api/later';
  import type { ScreenLog } from '../../lib/api/types';
  import { clock } from '../../lib/clock.svelte';
  import { ago, midway } from '../../lib/format/time';
  import { Button, IconButton, Sheet } from '../../lib/ui';

  /** What the app on a screen wrote down about itself and left with the house, to read, keep or delete. */
  const logs = laterData.logs();
  const list = $derived((logs.data ?? []).filter((l) => !marks.gone(`log/${l.id}`)));

  /** A log is small: in kilobytes. */
  const weight = (bytes: number) => `${Math.max(1, Math.round(bytes / 1024))} KB`;

  let open = $state(false);
  let reading = $state.raw<ScreenLog>();
  let text = $state('');
  async function read(l: ScreenLog): Promise<void> {
    reading = l;
    text = '';
    open = true;
    try {
      const res = await fetch(logUrl(l.id), { credentials: 'same-origin' });
      if (!res.ok) throw new ApiError(res.status, 'log', "That log didn't open. Try again in a moment.");
      const got = await res.text();
      if (reading?.id === l.id) text = got;
    } catch (err) {
      open = false;
      notices.fail(err);
    }
  }
  const remove = (l: ScreenLog) =>
    marks.remove({
      id: `log/${l.id}`,
      say: `The log from ${l.name} is deleted.`,
      send: () => later.removeLog(l.id),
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
        <Button size="s" onclick={() => void read(l)}>Read</Button>
        <a class="t-label keep" href={logUrl(l.id)} download>Download</a>
        <IconButton icon="trash" label="Delete the log from {l.name}" size="s" onclick={() => remove(l)} />
      </li>
    {/each}
  </ul>
{:else if logs.error}
  <p class="t-label ink-2">{logs.error.message}</p>
{:else}
  <p class="t-body ink-2">No screen has left one. The app on a screen sends it from its own settings.</p>
{/if}

<Sheet bind:open title={reading ? `Log from ${reading.name}` : 'Log'} size="l">
  <pre class="t-small" tabindex="-1">{text || 'Reading it...'}</pre>
</Sheet>

<style>
  li {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3.5rem;
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  .keep {
    color: var(--ink-2);
    text-decoration: underline;
    text-underline-offset: 0.25em;
  }
  pre {
    overflow: auto;
    max-height: 60vh;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
