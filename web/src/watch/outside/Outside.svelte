<script lang="ts">
  import { notices } from '../../lib/api';
  import { Button, Sheet } from '../../lib/ui';

  let { url, title, note, done }: { url: string; title: string; note: string; done: () => void } = $props();
  let open = $state(true);
  let field = $state<HTMLInputElement>();

  const agent = navigator.userAgent;
  /** Where a phone lets a page hand an address to VLC. Elsewhere it is pasted there. */
  const vlc = $derived(
    /android/i.test(agent)
      ? `intent:${url.replace(/^https?:/, '')}#Intent;scheme=${url.split(':')[0]};package=org.videolan.vlc;type=video/*;end`
      : /iphone|ipad/i.test(agent)
        ? `vlc-x-callback://x-callback-url/stream?url=${encodeURIComponent(url)}`
        : undefined,
  );
  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      notices.say('Stream URL copied.', { kind: 'good' });
    } catch {
      field?.select(); // no clipboard over plain http: it is selected, to copy by hand
      notices.say('Copy the selected URL.', { kind: 'info' });
    }
  }
</script>

<Sheet bind:open title="Open in another app" onclose={done}>
  <p class="t-body">Open {title} in another app with this stream URL. {note}</p>
  <input bind:this={field} class="t-small num" readonly value={url} aria-label="Stream URL" />
  <p class="t-small ink-2">
    In VLC on a computer, choose Media, then Open Network Stream. Your progress won't be saved in another app.
  </p>
  {#snippet actions()}
    {#if vlc}<Button kind="primary" href={vlc}>Open in VLC</Button>{/if}
    <Button kind={vlc ? 'quiet' : 'primary'} icon="copy" onclick={() => void copy()}>Copy stream URL</Button>
  {/snippet}
</Sheet>

<style>
  input {
    width: 100%;
    min-height: var(--control);
    margin-block: var(--s12);
    padding-inline: var(--s12);
    border-radius: var(--round);
    background: var(--glass-1);
    color: var(--ink-1);
  }
</style>
