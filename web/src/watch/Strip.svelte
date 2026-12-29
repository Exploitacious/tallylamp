<script lang="ts">
  import { onMount } from 'svelte';
  import { data, session, type Scope } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { look, starHint } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { cardOf } from '../lib/player/lineup.svelte';
  import { Button, Chips, EmptyState, Field, IconButton, Skeleton, VirtualRows } from '../lib/ui';
  import { router } from '../router';
  import Unread from '../lib/ui/Unread.svelte';
  import { stage } from './stage.svelte';
  import StripRow from './StripRow.svelte';

  /**
   * The channels over the picture. Moving through them costs nothing: only a press tunes. On an upright phone it is not over
   * anything, it is the lower half of the player.
   */
  interface Props {
    inline?: boolean;
  }
  let { inline = false }: Props = $props();

  const list = player.channels;
  const scopes = data.scopes();
  /** The ones worth a chip here; provider groups and countries stay in the guide. */
  const chips = $derived.by(() => {
    const all = (scopes.data ?? []).filter(
      (s: Scope) => s.count > 0 && ['personal', 'lineup', 'genre'].includes(s.kind) && !s.id.startsWith('hidden'),
    );
    return all.map((s) => ({ value: s.id, label: s.name, hue: s.hue }));
  });
  let typed = $state(list.q);
  let rows = $state<{ show(i: number, how?: 'near' | 'center'): void; go(i: number): boolean }>();
  let at = $state(0);
  let box = $state<HTMLElement>();
  let wait: ReturnType<typeof setTimeout> | undefined;
  const here = $derived(player.zapping?.key ?? player.card?.key);

  /** Opens on the channel that is on, with its neighbors around it. */
  async function settle(move: boolean) {
    const key = player.card?.key;
    const i = key ? await list.find(key) : -1;
    if (i >= 0) at = i;
    requestAnimationFrame(() => {
      if (i >= 0) rows?.show(i, 'center');
      if (move && !box?.contains(document.activeElement)) rows?.go(Math.max(0, i));
    });
  }
  onMount(() => {
    if (!list.scope) list.open(player.card?.fav ? 'fav' : 'mine');
    void settle(!inline && !look.touch);
    if (inline) return () => clearTimeout(wait);
    const drop = router.pushLayer(() => stage.panel === 'strip' && (stage.panel = ''));
    return () => {
      clearTimeout(wait);
      drop();
    };
  });
  function scope(id: string) {
    typed = '';
    at = 0;
    list.open(id);
    void settle(false);
  }
  function filter() {
    clearTimeout(wait);
    wait = setTimeout(() => {
      at = 0;
      list.open(list.scope || 'mine', typed.trim());
    }, 140);
  }
  function tune(i: number) {
    const l = list.get(i);
    if (!l) return;
    player.lineup = [];
    player.tuneTo(cardOf(l, clock.now()));
    if (!inline) stage.panel = '';
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section
  bind:this={box}
  class={['strip', { inline }]}
  aria-label="Channels"
  data-layer={inline ? undefined : ''}
  data-over-picture
  onkeydown={(e) => {
    // Typing goes to the filter from anywhere in the list.
    if (inline || look.remote || e.ctrlKey || e.metaKey || e.altKey || !/^[a-z0-9]$/i.test(e.key)) return;
    const input = box?.querySelector('input');
    if (input && document.activeElement !== input) input.focus();
  }}
>
  <header>
    {#if chips.length}
      <div class="chips"><Chips label="Channel list" {chips} value={list.scope} onchange={scope} /></div>
    {:else if !scopes.data && scopes.error}
      <Unread
        title="Couldn't load your lists"
        why={scopes.error.message}
        busy={scopes.busy}
        again={() => scopes.refresh()}
      />
    {:else if !scopes.data}
      <Skeleton w="14rem" />
    {/if}
    <div class="find">
      <Field
        bind:value={typed}
        label="Filter channels"
        quiet
        icon="filter"
        placeholder="Filter channels"
        clear
        oninput={filter}
        onfocusout={() => typed !== list.q && filter()}
        onkeydown={(e: KeyboardEvent) => {
          if (e.key === 'Escape' && (typed || !inline)) {
            // The filter first, then the list it is in.
            e.preventDefault();
            e.stopPropagation();
            if (!typed) return void (stage.panel = '');
            typed = '';
            filter();
          } else if (e.key === 'Enter') tune(at);
          else if (e.key === 'ArrowDown') {
            e.preventDefault();
            rows?.go(0);
          }
        }}
      />
      {#if !inline}<IconButton icon="close" label="Close channel list" onclick={() => (stage.panel = '')} />{/if}
    </div>
  </header>

  <div class="scroll">
    {#if list.problem && list.total < 0}
      <div class="none">
        <EmptyState small title="Couldn't load channels" say={list.problem.message} icon="warn">
          <Button size="s" onclick={() => list.refresh()}>Try again</Button>
        </EmptyState>
      </div>
    {:else if list.total < 0}
      <div class="wait" aria-hidden="true">
        {#each { length: 9 } as _, i (i)}<div>
            <Skeleton kind="tube" w="3.5rem" h="2.1875rem" /><Skeleton w="{9 + (i % 4)}rem" />
          </div>{/each}
      </div>
    {:else if list.total === 0}
      <div class="none">
        <EmptyState
          small
          title={typed ? 'No matching channels' : 'This list is empty'}
          say={typed
            ? 'Use Search to look through every channel.'
            : list.scope === 'fav'
              ? `${starHint()}.`
              : 'Choose another list above.'}
          icon="channels"
        />
      </div>
    {:else}
      <VirtualRows
        bind:this={rows}
        bind:at
        total={list.total}
        get={list.get}
        onrange={list.need}
        height={4}
        label="Channels"
        name="strip"
      >
        {#snippet row(l, { tabindex, index })}
          <StripRow
            of={l}
            current={l?.channel.key === here}
            {tabindex}
            onpress={() => tune(index)}
            failed={list.problem?.message}
            again={() => list.need(index, index + 1)}
          />
        {/snippet}
      </VirtualRows>
    {/if}
  </div>
  {#if session.kid && !inline}<p class="t-small foot">Only your channels are shown.</p>{/if}
</section>

<style>
  .strip {
    position: absolute;
    inset: 0 auto 0 0;
    z-index: 4;
    display: flex;
    flex-direction: column;
    width: min(27rem, 100vw);
    background: var(--glass-0);
    color: var(--ink-1);
    box-shadow: var(--shadow);
    animation: in var(--calm) var(--ease);
    pointer-events: auto;
    --gutter: var(--s16);
  }
  header {
    display: grid;
    gap: var(--s8);
    padding: calc(var(--s16) + env(safe-area-inset-top, 0px)) var(--s16) var(--s12);
    padding-left: calc(var(--s16) + env(safe-area-inset-left, 0px));
    box-shadow: 0 1px var(--line-1);
  }
  .chips {
    min-width: 0;
  }
  /* What goes on past the edge fades there: a word cut in half reads as a mistake. */
  .chips :global(.chips) {
    padding-right: var(--s32);
    mask-image: linear-gradient(to right, var(--video) calc(100% - 2rem), transparent);
  }
  .find {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
  .find > :global(.field) {
    flex: 1;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow: auto;
    overscroll-behavior: contain;
    padding: var(--s8) var(--s8) var(--s16);
    padding-left: calc(var(--s8) + env(safe-area-inset-left, 0px));
  }
  .none {
    padding: var(--s16);
  }
  .wait {
    display: grid;
    gap: var(--s4);
  }
  .wait > div {
    display: flex;
    align-items: center;
    gap: var(--s12);
    height: 3.75rem;
    padding-left: 3rem;
  }
  .foot {
    padding: var(--s8) var(--s16) var(--s16);
    color: var(--ink-2);
  }

  :global([data-tv]) .strip {
    width: 28rem;
  }
  :global([data-tv]) .strip:not(.inline) header {
    padding: 1.8334rem var(--s16) var(--s12) 2.6667rem;
  }
  :global([data-tv]) .strip .scroll {
    padding-left: 2rem;
  }
  /* The lower half of an upright phone. */
  .inline {
    position: static;
    flex: 1;
    width: auto;
    min-height: 0;
    box-shadow: none;
    animation: none;
  }
  .inline header {
    padding: 0 var(--s16) var(--s8);
  }
  .inline .find {
    display: none;
  }
  .inline .scroll {
    padding-bottom: calc(var(--s16) + env(safe-area-inset-bottom, 0px));
  }
  @keyframes in {
    from {
      transform: translateX(-100%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .strip {
      animation-name: fade;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
</style>
