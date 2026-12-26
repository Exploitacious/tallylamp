<script lang="ts">
  import { untrack } from 'svelte';
  import { ApiError, invalidate, session } from '../lib/api';
  import { Button, EmptyState, Field, Icon, Switch } from '../lib/ui';
  import { router } from '../router';
  import { later } from '../lib/api/later';
  import { first as always } from './settings/trust';

  /** Where a code scanned off a new screen leads: an adult looks at both and lets it in. */
  const clean = (s: string) =>
    s
      .toUpperCase()
      .replace(/[^A-Z]/g, '')
      .slice(0, 6);
  let code = $state(untrack(() => clean(router.match?.query.get('code') ?? '')));
  const scanned = untrack(() => code.length === 6);
  let typing = $state(!scanned);
  let wrong = $state<string>();
  let busy = $state(false);
  let done = $state(false);
  let first = $state(false);

  async function approve() {
    busy = true;
    wrong = undefined;
    try {
      await later.pairApprove(code, first);
      done = true;
      invalidate('screens');
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.message;
      typing = true;
    } finally {
      busy = false;
    }
  }
</script>

{#if session.kid}
  <EmptyState title="Ask a grown-up" say="Only an adult can let a new screen in." icon="lock" />
{:else if done}
  <EmptyState
    title="It's in"
    say="The new screen asks who's watching now. Its name and what it may do are in Settings."
    icon="check"
  >
    <Button kind="primary" href={router.href('home')} data-autofocus>Done</Button>
    <Button href={router.href('settings', { section: 'screens' })}>Screens in this house</Button>
  </EmptyState>
{:else}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      if (code.length === 6 && !busy) void approve();
    }}
  >
    <h1 class="t-title">Let a new screen in?</h1>
    {#if typing}
      <Field
        value={code}
        oninput={(e) => {
          code = clean(e.currentTarget.value);
          e.currentTarget.value = code;
          wrong = undefined;
        }}
        label="The code on the new screen"
        placeholder="Six letters"
        maxlength={8}
        autocapitalize="characters"
        error={wrong}
        autofocus
      />
    {:else}
      <p class="code" aria-label="Code {code.split('').join(' ')}">
        <span>{code.slice(0, 3)}</span><span>{code.slice(3)}</span>
      </p>
      <p class="t-body ink-2">
        Check that the new screen shows the same letters. It can then watch and change things here.
      </p>
    {/if}
    <Switch label={always.label} note="For the TV everybody sits in front of. {always.note}" bind:checked={first} />
    <div class="do">
      <Button
        kind="primary"
        size="l"
        type="submit"
        {busy}
        disabled={code.length !== 6}
        data-autofocus={typing ? undefined : ''}
      >
        Let it in
      </Button>
      <Button size="l" kind="quiet" onclick={() => router.back()}>{typing ? 'Not now' : "It's not the same"}</Button>
    </div>
    <p class="t-small ink-3 safe"><Icon name="lock" size={1} />A code works once, for five minutes.</p>
  </form>
{/if}

<style>
  form {
    display: grid;
    gap: var(--s24);
    max-width: 26rem;
    padding-top: var(--s24);
  }
  .code {
    display: flex;
    gap: 0.9rem;
    font-size: var(--t-display);
    line-height: var(--t-display-l);
    font-weight: 680;
    font-stretch: 118%;
    letter-spacing: 0.06em;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .safe {
    display: flex;
    align-items: center;
    gap: var(--s8);
  }
</style>
