<script lang="ts">
  import { onMount } from 'svelte';
  import PairCode from '../frame/PairCode.svelte';
  import { ApiError, session } from '../lib/api';
  import { focusFirst, keys } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { screenKind, screenName } from '../lib/screen';
  import { Button, Field, Wordmark } from '../lib/ui';
  import NoticeHost from '../lib/ui/NoticeHost.svelte';
  import { later } from '../lib/api/later';

  // Nobody types a password with four arrows if they can help it: a TV shows a code first, everything else asks.
  let way = $state<'password' | 'code'>(look.tv ? 'code' : 'password');
  let password = $state('');
  let name = $state(screenName());
  let wrong = $state<string>();
  let busy = $state(false);

  onMount(() => {
    if (look.tv) focusFirst(document);
    return keys.start();
  });

  async function go() {
    busy = true;
    wrong = undefined;
    try {
      session.apply(await later.signIn({ password, screen: name.trim() || screenName(), kind: screenKind() }));
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<main class={{ code: way === 'code' }}>
  <Wordmark size={2} />
  {#if way === 'password'}
    <form
      onsubmit={(e) => {
        e.preventDefault();
        void go();
      }}
    >
      <Field
        bind:value={password}
        label="House password"
        type="password"
        autocomplete="current-password"
        error={wrong}
        autofocus
      />
      <Field
        bind:value={name}
        label="What to call this screen"
        maxlength={40}
        hint="The others see it when something plays here."
      />
      <Button kind="primary" size="l" type="submit" {busy} disabled={!password}>Come in</Button>
    </form>
    <Button kind="quiet" icon="phone" class="other" onclick={() => (way = 'code')}>
      Use a phone that's already in
    </Button>
  {:else}
    <h1 class="t-title">Let this screen in</h1>
    <PairCode {name} />
    <Button
      kind="quiet"
      icon="keyboard"
      class="other"
      data-autofocus
      onclick={() => {
        way = 'password';
      }}
    >
      Type the house password instead
    </Button>
  {/if}
</main>
<NoticeHost />

<style>
  main {
    display: grid;
    align-content: center;
    justify-items: stretch;
    gap: var(--s32);
    min-height: 100vh;
    min-height: 100dvh;
    width: min(22rem, 100vw - 2 * var(--gutter));
    margin: 0 auto;
    padding-block: var(--s32);
  }
  .code {
    width: min(38rem, 100vw - 2 * var(--gutter));
    justify-items: start;
  }
  form {
    display: grid;
    gap: var(--s16);
  }
  main > :global(.other) {
    justify-self: start;
    margin-left: calc(-1 * var(--s12));
  }
</style>
