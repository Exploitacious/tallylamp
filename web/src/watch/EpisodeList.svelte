<script lang="ts">
  import { data, type EpisodeLine } from '../lib/api';
  import { scrollParent } from '../lib/focus';
  import { left, span } from '../lib/format/time';
  import { player } from '../lib/player';
  import { Chips, EmptyState, Icon, Skeleton, Wide } from '../lib/ui';
  import Unread from '../lib/ui/Unread.svelte';

  /** The seasons and episodes of the show that is on, opened at the one that is playing. */
  interface Props {
    onpick?: () => void;
  }
  let { onpick }: Props = $props();
  const key = $derived(player.card?.key ?? '');
  const show = $derived(key.split('/')[0]!);
  const page = $derived(data.title(show));
  const seasons = $derived(page.data?.seasons ?? []);
  let picked = $state<string>();
  const season = $derived(seasons.find((s) => String(s.number) === (picked ?? key.split('/')[1])) ?? seasons[0]);
  const title = $derived(player.card?.title ?? '');
  // Still on their way from the provider: asked again, as the show's own page does.
  $effect(() => {
    if (!page.data?.pending) return;
    const again = setInterval(() => void page.refresh(), 4000);
    return () => clearInterval(again);
  });

  function play(e: EpisodeLine) {
    onpick?.();
    if (e.key === key) return;
    void player.play(
      { key: e.key },
      { card: { key: e.key, kind: 'episode', title, ...(e.name ? { sub: e.name } : {}) }, how: 'strip' },
    );
  }
  const line = (e: EpisodeLine) =>
    e.key === key
      ? 'Playing now'
      : e.progress && e.progress.dur
        ? left(e.progress.dur - e.progress.pos)
        : [e.runtimeMin ? span(e.runtimeMin * 60) : '', e.seen ? 'watched' : ''].filter(Boolean).join(', ');
  /**
   * The one that is on is in sight from the start. Its own list is scrolled and no box around it: on a small phone the
   * player's lower half scrolls too, and the title went out of sight with it.
   */
  const near = (on: boolean) => (el: HTMLElement) => {
    if (on)
      requestAnimationFrame(() => {
        const box = scrollParent(el);
        if (!box) return;
        const [it, room] = [el.getBoundingClientRect(), box.getBoundingClientRect()];
        // In the middle of what is on the screen of it: its foot may be further down than the window.
        const shown = Math.min(room.bottom, innerHeight) - room.top;
        box.scrollTop += it.top - room.top - Math.max(0, (shown - it.height) / 2);
      });
  };
</script>

{#if seasons.length > 1}
  <Chips
    label="Season"
    chips={seasons.map((s) => ({ value: String(s.number), label: s.number ? `Season ${s.number}` : 'Specials' }))}
    value={String(season?.number)}
    onchange={(v) => (picked = v)}
  />
{/if}
{#if page.waiting || (page.data?.pending && !season && !page.error)}
  {#each { length: 5 } as _, i (i)}
    <div class="ep">
      <span class="still"><Skeleton kind="tube" ratio="16/9" /></span><Skeleton w="{8 + (i % 3) * 2}rem" />
    </div>
  {/each}
{:else if !season && page.error}
  <Unread title="Couldn't load episodes" why={page.error.message} busy={page.busy} again={() => page.refresh()} />
{:else if !season}
  <EmptyState small title="No episodes" say="Your provider lists no episodes for this show." icon="shows" />
{:else}
  <ul data-nav="list">
    {#each season.episodes as e (e.key)}
      <li {@attach near(e.key === key)}>
        <button
          type="button"
          class={['ep', { on: e.key === key, seen: e.seen && e.key !== key }]}
          aria-current={e.key === key ? 'true' : undefined}
          data-autofocus={e.key === key ? '' : undefined}
          onclick={() => play(e)}
        >
          <span class="still">
            <Wide
              card={{
                kind: 'episode',
                title: `${e.number}`,
                ...(e.stillId ? { wide: e.stillId } : {}),
                hue: player.card?.hue ?? 'film',
                ...(e.progress ? { progress: e.progress } : {}),
              }}
              width={128}
            />
          </span>
          <span class="words">
            <span class="t-label cut-2">{e.number}. {e.name ?? `Episode ${e.number}`}</span>
            <span class="t-small ink-2 num">{line(e)}</span>
          </span>
          {#if e.seen && e.key !== key}<span class="ink-3"><Icon name="check" size={1.125} /></span>{/if}
        </button>
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    margin-top: var(--s8);
  }
  .ep {
    display: flex;
    align-items: center;
    gap: var(--s12);
    width: calc(100% + 2 * var(--s8));
    margin-inline: calc(-1 * var(--s8));
    padding: var(--s8);
    border-radius: var(--round);
  }
  .still {
    flex: none;
    width: 7.5rem;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
  }
  .on {
    background: var(--glass-2);
  }
  .seen .still {
    opacity: 0.6;
  }
  @media (hover: hover) {
    button.ep:hover {
      background: var(--glass-2);
    }
  }
  /* Large text on a narrow phone: the picture would leave the episode's name a few letters. */
  @media (max-width: 19rem) {
    .still {
      display: none;
    }
  }
</style>
