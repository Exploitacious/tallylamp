<script lang="ts" module>
  /** Images this visit has already drawn: they come from memory, so they do not fade in again. */
  const seen = new Set<string>();
  /** And the ones that cannot be had: nobody asks for those again. */
  const none = new Set<string>();
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { imageFor } from '../api/client';

  interface Props {
    /** Image id; nothing is drawn without one. */
    id: string | undefined;
    /** How wide it is shown, in CSS pixels, to pick a size from the cache. */
    width: number;
    fit?: 'cover' | 'contain';
    /** The space before the image arrives. */
    tone?: string | undefined;
    /** Above the fold: ask for it first. */
    eager?: boolean;
    /** Drawn when there is no image or it did not load. */
    instead?: Snippet;
    /** The picture is here. */
    onarrive?: (id: string, img: HTMLImageElement) => void;
  }
  let { id, width, fit = 'cover', tone, eager = false, instead, onarrive }: Props = $props();

  let failed = $state<string>();
  const show = $derived(id && failed !== id && !none.has(id) ? id : undefined);

  /** A network that hiccuped is no reason to go without the picture for good: it is asked for once more, out of sight. */
  function gone(what: string) {
    failed = what;
    setTimeout(() => {
      if (failed !== what || id !== what) return;
      const probe = new Image();
      probe.onload = () => {
        if (failed === what) failed = undefined;
      };
      probe.onerror = () => none.add(what);
      probe.src = imageFor(what, width);
    }, 12_000);
  }

  /** Set when the picture arrives; starts over with the next one. */
  let loaded = $derived(!!id && seen.has(id));
  /** One that was kept on this screen is here before anybody could see it missing: it does not fade in. */
  const made = performance.now();
  let kept = $state(false);
</script>

{#if show}
  <img
    class={[fit, { loaded, kept }]}
    style:background-color={loaded ? null : tone}
    alt=""
    loading={eager ? 'eager' : 'lazy'}
    decoding="async"
    draggable="false"
    src={imageFor(show, width)}
    onload={(e) => {
      onarrive?.(show, e.currentTarget as HTMLImageElement);
      kept = performance.now() - made < 180;
      loaded = true;
      if (seen.size > 5000) seen.clear();
      seen.add(show);
    }}
    onerror={() => gone(show)}
  />
{:else}
  {@render instead?.()}
{/if}

<style>
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    color: transparent;
    user-select: none;
    opacity: 0;
    transition: opacity var(--calm) linear;
  }
  .contain {
    object-fit: contain;
  }
  .loaded {
    opacity: 1;
  }
  .kept {
    transition: none;
  }
</style>
