<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Button, Icon } from '../../lib/ui';

  /** One of the four: closed and quiet before its turn, open while it is on, and a line that says what was chosen after. */
  interface Props {
    n: number;
    title: string;
    state: 'later' | 'now' | 'done';
    /** What was chosen. */
    sum?: string | undefined;
    onchange?: (() => void) | undefined;
    children: Snippet;
  }
  let { n, title, state, sum, onchange, children }: Props = $props();
</script>

<section class={state} aria-current={state === 'now' ? 'step' : undefined}>
  <header>
    <span class="n t-head num" aria-hidden="true">
      {#if state === 'done'}<Icon name="check" size={1.25} />{:else}{n}{/if}
    </span>
    <div class="words">
      <h2 class={state === 'now' ? 't-title' : 't-head'}>{title}</h2>
      {#if state === 'done' && sum}<p class="t-body ink-2">{sum}</p>{/if}
    </div>
    {#if state === 'done' && onchange}<Button size="s" onclick={onchange}>Change</Button>{/if}
  </header>
  {#if state === 'now'}<div class="body">{@render children()}</div>{/if}
</section>

<style>
  section {
    padding: var(--s24) 0;
    border-top: 1px solid var(--line-1);
  }
  header {
    display: flex;
    align-items: center;
    gap: var(--s16);
  }
  .n {
    display: grid;
    place-items: center;
    flex: none;
    align-self: flex-start;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 0.75rem;
    corner-shape: squircle;
    background: var(--glass-2);
  }
  .now .n {
    background: var(--ink-1);
    color: var(--on-ink);
  }
  .later header {
    color: var(--ink-3);
  }
  .words {
    display: grid;
    flex: 1;
    gap: 0.125rem;
    min-width: 0;
  }
  .body {
    padding: var(--s24) 0 var(--s8) calc(2.25rem + var(--s16));
  }
  @media (max-width: 639px) {
    .body {
      padding-left: 0;
    }
  }
  /* Large text on a phone: the step's name has a line of its own, under its number. */
  @media (max-width: 18rem) {
    header {
      flex-wrap: wrap;
    }
    .words {
      flex-basis: 100%;
    }
  }
</style>
