<script lang="ts">
  import { house, type Prompt, type PromptOption } from '../lib/api';
  import { answerPrompt } from '../lib/api/acts';
  import { play } from '../lib/actions';
  import { focusFirst } from '../lib/focus';
  import { clock } from '../lib/clock.svelte';
  import { look } from '../lib/look.svelte';
  import { Button, Lamp } from '../lib/ui';

  // One question at a time, over whatever is on. It never blocks the picture and always says what happens by itself.
  /** All the time there was. */
  let whole = $state(20);
  const p = $derived(house.prompts[0]);
  const rest = $derived(p?.deadline ? Math.min(whole, Math.max(0, p.deadline - clock.second)) : undefined);
  const fallback = $derived(p?.options.find((o) => o.id === p.default)?.label ?? p?.default);
  let box = $state<HTMLElement>();

  $effect(() => {
    if (!p || !box) return;
    whole = Math.max(1, p.deadline - clock.now());
    box.showPopover?.();
    if (look.remote) focusFirst(box);
  });
  // Notices stand above the question, not under it.
  $effect(() => {
    if (!p || !box) return;
    document.documentElement.style.setProperty('--ask', `${box.offsetHeight + 8}px`);
    return () => document.documentElement.style.removeProperty('--ask');
  });
  // The server has done the default by now. When that means playing something, that part is ours.
  $effect(() => {
    if (!p || rest !== 0) return;
    const target = p.options.find((o) => o.id === p.default)?.play;
    house.withdraw(p.id);
    // Not for a question from before this page was open: its time ran out without anybody seeing it.
    if (target && whole > 1) play(target, undefined, undefined, { again: true });
  });
  function answer(p: Prompt, o: PromptOption) {
    void answerPrompt(p, o);
    if (o.play) play(o.play);
  }
</script>

{#if p}
  {#key p.id}
    <div
      bind:this={box}
      class="prompt"
      popover="manual"
      role="alertdialog"
      aria-labelledby="prompt-t"
      data-layer={look.remote ? '' : undefined}
      data-fixed
    >
      <div class="words">
        <p id="prompt-t" class="t-head">{p.title}</p>
        {#if p.body}<p class="t-body ink-2">{p.body}</p>{/if}
      </div>
      <div class="do" data-nav="row">
        {#each p.options as o, i (o.id)}
          <Button
            kind={i === 0 && !o.note ? 'primary' : 'plain'}
            data-autofocus={o.id === p.default ? '' : undefined}
            note={o.note}
            onclick={() => answer(p, o)}
          >
            {o.label}
          </Button>
        {/each}
      </div>
      {#if rest !== undefined}
        <p class="t-small ink-2 num foot">
          <Lamp state="asking" size={0.625} />In {rest} seconds: {fallback?.replace(/^\w/, (c) => c.toLowerCase())}
        </p>
        <span class="drain" style:transform="scaleX({rest / whole})"></span>
      {/if}
    </div>
  {/key}
{/if}

<style>
  .prompt {
    position: fixed;
    inset: auto auto calc(var(--s32) + var(--tabs) + var(--dock)) 50%;
    z-index: 85;
    display: flex;
    flex-direction: column;
    gap: var(--s16);
    width: min(30rem, calc(100vw - 2 * var(--s16)));
    margin: 0;
    padding: var(--s24);
    border: 0;
    border-radius: var(--sheet);
    background: var(--glass-1);
    color: var(--ink-1);
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
    /*
     * With large text the question is taller than a small window: its words scroll, and the answers and the count stay in
     * sight. Where even those do not fit, the whole box scrolls.
     */
    max-height: calc(100vh - var(--s32) - var(--s16) - var(--tabs) - var(--dock));
    overflow: hidden auto;
    transform: translateX(-50%);
    animation: in var(--calm) var(--ease);
  }
  .words {
    display: grid;
    gap: var(--s4);
    min-height: 1.5rem; /* a line of it, however little room there is */
    overflow-y: auto;
    /* A shade at an edge says that there is more past it: the covers move with the words, the shades stay. */
    background:
      linear-gradient(var(--glass-1) 40%, transparent) top / 100% 2rem no-repeat local,
      linear-gradient(transparent, var(--glass-1) 60%) bottom / 100% 2rem no-repeat local,
      linear-gradient(var(--line-2), transparent) top / 100% 0.75rem no-repeat scroll,
      linear-gradient(transparent, var(--line-2)) bottom / 100% 0.75rem no-repeat scroll;
  }
  .do {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .foot {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--s8);
  }
  .drain {
    position: absolute;
    inset: auto 0 0;
    height: 0.1875rem;
    background: var(--ink-1);
    transform-origin: left;
    transition: transform 1s linear;
  }
  /* Large text on a narrow phone: the question takes the smaller role, and less room around it. */
  @media (max-width: 19rem) {
    .prompt {
      gap: var(--s8);
      /* It may lie over the small player for as long as it is up: a picture gives way to the answers. */
      bottom: calc(var(--s8) + var(--tabs));
      max-height: calc(100vh - var(--s16) - var(--tabs));
      max-height: calc(100dvh - var(--s16) - var(--tabs));
      width: calc(100vw - 2 * var(--s4));
      padding: var(--s8);
    }
    /* The answers take the whole width and little around their words, so that they are short enough to be seen at once. */
    .do > :global(.button) {
      flex: 1 1 100%;
      padding-inline: var(--s4);
    }
    .do :global(.says) {
      text-wrap: wrap;
    }
    /* The count stands over the answers, where it is not the part left below; its lamp gives its room to it. */
    .foot {
      order: 1;
    }
    .foot > :global(:first-child) {
      display: none;
    }
    .do {
      order: 2;
    }
    .words {
      min-height: 2.75rem;
    }
    .words > p.t-head {
      font-size: var(--t-label);
      line-height: var(--t-label-l);
      font-stretch: var(--t-label-w);
    }
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translate(-50%, 1rem);
    }
  }
</style>
