<script lang="ts">
  import { untrack } from 'svelte';
  import { ApiError, invalidate, session } from '../lib/api';
  import { Button, EmptyState, Field, Icon, Switch } from '../lib/ui';
  import { router } from '../router';
  import { later } from '../lib/api/later';
  import { first as always } from './settings/trust';

  /** Where a code scanned off a new device leads: an adult looks at both and pairs it. */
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
  <EmptyState title="Adult profile required" say="Switch to an adult profile to pair a device." icon="lock" />
{:else if done}
  <EmptyState
    title="Device paired"
    say="Choose a profile on the new device. Its name and permissions are in Settings, under Devices."
    icon="check"
  >
    <Button kind="primary" href={router.href('home')} data-autofocus>Done</Button>
    <Button href={router.href('settings', { section: 'screens' })}>Manage devices</Button>
  </EmptyState>
{:else}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      if (code.length === 6 && !busy) void approve();
    }}
  >
    <h1 class="t-title">Pair a new device</h1>
    {#if typing}
      <Field
        value={code}
        oninput={(e) => {
          code = clean(e.currentTarget.value);
          e.currentTarget.value = code;
          wrong = undefined;
        }}
        label="Pairing code"
        placeholder="Enter six letters"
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
        Make sure the new device shows the same code. Once paired, it can watch TV and change your shared settings.
      </p>
    {/if}
    <Switch label={always.label} note="Use this for your main TV. {always.note}" bind:checked={first} />
    <div class="do">
      <Button
        kind="primary"
        size="l"
        type="submit"
        {busy}
        disabled={code.length !== 6}
        data-autofocus={typing ? undefined : ''}
      >
        Pair device
      </Button>
      <Button size="l" kind="quiet" onclick={() => router.back()}>{typing ? 'Cancel' : "Codes don't match"}</Button>
    </div>
    <p class="t-small ink-3 safe"><Icon name="lock" size={1} />A code works once and expires after 5 minutes.</p>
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
