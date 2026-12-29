<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { place } from '../lib/format/time';
  import { screenKind } from '../lib/screen';
  import { Button, Qr } from '../lib/ui';
  import { later } from '../lib/api/later';

  /**
   * A code this screen shows and somebody who is already in lets through from a phone. A code lives five minutes; while this
   * is on screen a new one takes over by itself, twice, and then waits for a press: a TV left on all night asks for nothing.
   */
  interface Props {
    /** What this screen will be called. */
    name: string;
  }
  let { name }: Props = $props();
  const RENEW = 2;

  let pair = $state.raw<{ code: string; secret: string; expires: number }>();
  let problem = $state<string>();
  let spent = $state(false);
  let renewed = 0;
  let alive = true;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const address = $derived(pair ? new URL(`pair?code=${pair.code}`, document.baseURI).href : '');
  const host = new URL(document.baseURI).host + new URL(document.baseURI).pathname.replace(/\/$/, '');
  const shown = $derived(pair ? [pair.code.slice(0, 3), pair.code.slice(3)] : ['', '']);
  const left = $derived(pair ? Math.max(0, pair.expires - clock.second) : 0);

  async function start() {
    clearTimeout(timer);
    problem = undefined;
    spent = false;
    pair = undefined;
    try {
      const p = await later.pair({ screen: name, kind: screenKind() });
      if (!alive) return;
      pair = p;
      poll();
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      problem = err.message;
    }
  }
  function poll() {
    timer = setTimeout(async () => {
      if (!alive || !pair) return;
      try {
        const { state } = await later.pairState(pair.secret, { deadline: 8000 });
        if (!alive) return;
        problem = undefined;
        if (state === 'approved') return void (await session.refresh());
        if (state === 'expired') {
          if (renewed++ < RENEW) return void (await start());
          spent = true;
          pair = undefined;
          return;
        }
      } catch (err) {
        if (!(err instanceof ApiError)) throw err;
        problem = err.message; // the code is still good; the next poll may get through
      }
      poll();
    }, 2000);
  }
  onMount(() => {
    void start();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  });
</script>

<div class="pair">
  <div class="qr">
    {#if pair}<Qr text={address} size={12} label="QR code for a phone that is signed in" />{/if}
  </div>
  <div class="how">
    <p class="t-body">
      On a phone signed in to Tallylamp, scan this QR code or open <b>{host}/pair</b> and enter this code.
    </p>
    <p class="code t-display num" aria-label={pair ? `Code ${pair.code.split('').join(' ')}` : 'Getting a code'}>
      {#each shown as half, i (i)}<span>{half || '\u2007\u2007\u2007'}</span>{/each}
    </p>
    {#if spent}
      <p class="t-label ink-2">Pairing wasn't approved in time.</p>
      <Button kind="primary" data-autofocus onclick={() => ((renewed = 0), void start())}>Get a new code</Button>
    {:else if problem}
      <p class="t-label" role="alert">{problem}</p>
      {#if !pair}<Button onclick={() => void start()}>Try again</Button>{/if}
    {:else}
      <p class="t-label ink-2 num" role="timer">{pair ? `Expires in ${place(left)}` : 'Getting a code…'}</p>
    {/if}
  </div>
</div>

<style>
  .pair {
    display: flex;
    flex-wrap: wrap;
    max-width: 100%;
    align-items: center;
    gap: var(--s32);
  }
  .qr {
    flex: none;
    width: 12rem;
    max-width: 100%;
    aspect-ratio: 1;
    border-radius: var(--tube-s);
    background: var(--glass-1);
  }
  .qr > :global(svg) {
    max-width: 100%;
    height: auto;
  }
  /* Beside the code to scan while there is room for the words, under it when large text leaves none. */
  .how {
    flex: 1 1 14rem;
    display: grid;
    justify-items: start;
    gap: var(--s16);
    max-width: 22rem;
  }
  b {
    overflow-wrap: anywhere;
  }
  /* Three letters are read as one: they wrap together. */
  .code {
    display: flex;
    flex-wrap: wrap;
    gap: 0 0.9rem;
  }
  .code span {
    white-space: nowrap;
  }
  @media (max-width: 639px) {
    :global(:root:not([data-tv])) .pair {
      flex-direction: column;
      align-items: flex-start;
      gap: var(--s24);
    }
    :global(:root:not([data-tv])) .how {
      flex: none;
    }
  }
</style>
