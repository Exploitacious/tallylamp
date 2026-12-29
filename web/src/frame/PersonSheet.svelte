<script lang="ts">
  import { session } from '../lib/api';
  import { setPrefs, signOut } from '../lib/api/acts';
  import { look } from '../lib/look.svelte';
  import { Button, Chips, PinPad, Sheet, Switch } from '../lib/ui';
  import { router } from '../router';
  import Avatar from './Avatar.svelte';
  import { Choosing, pinLabel } from './choose.svelte';

  interface Props {
    open: boolean;
    onhelp: () => void;
  }
  let { open = $bindable(), onhelp }: Props = $props();

  const who = new Choosing(() => {
    open = false;
    router.go(router.href('home'));
  });
  $effect(() => {
    if (!open) who.stop();
  });
  const others = $derived((session.boot?.profiles ?? []).filter((p) => p.id !== session.profile?.id));
</script>

<Sheet bind:open title={session.profile?.name ?? 'You'} size="s">
  <div class="stack">
    {#if others.length}
      <div class="people" role="group" aria-label="Choose another profile">
        {#each others as p (p.id)}
          <button type="button" class="t-label" aria-pressed={who.asking?.id === p.id} onclick={() => void who.pick(p)}>
            <Avatar profile={p} size={3} /><span class="cut">{p.name}</span>
          </button>
        {/each}
      </div>
    {/if}
    {#if who.asking}
      <PinPad label={pinLabel(who.asking)} onpin={who.pin} />
    {/if}

    <div class="group">
      <h3 class="t-label ink-2">Appearance</h3>
      <Chips
        label="Appearance"
        wrap
        value={session.prefs.theme}
        chips={[
          { value: 'auto', label: 'Use device theme' },
          { value: 'dark', label: 'Dark' },
          { value: 'light', label: 'Light' },
          { value: 'black', label: 'Black' },
        ]}
        onchange={(theme) => setPrefs({ theme })}
      />
    </div>
    <Switch
      checked={look.remote}
      label="TV mode"
      note="Larger text and controls for a TV remote. A narrow window keeps its usual layout. This device only."
      onchange={(on) => look.setTv(on)}
    />

    <div class="links" data-nav="list">
      <Button wide kind="quiet" icon="settings" onclick={() => router.go(router.href('settings'))}>Settings</Button>
      {#if !look.touch || look.remote}<Button
          wide
          kind="quiet"
          icon="keyboard"
          onclick={() => ((open = false), onhelp())}
        >
          {look.remote ? 'Remote buttons' : 'Keyboard shortcuts'}
        </Button>{/if}
      {#if !session.kid}<Button wide kind="quiet" icon="signOut" onclick={() => void signOut()}>
          Sign out of this device
        </Button>{/if}
    </div>
  </div>
</Sheet>

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s24);
  }
  .people {
    display: flex;
    gap: var(--s16);
    overflow-x: auto;
    padding: 0.25rem;
    margin: -0.25rem;
  }
  .people button {
    display: grid;
    justify-items: center;
    gap: var(--s8);
    width: 4.5rem;
    padding: var(--s8) 0;
    border-radius: var(--round);
  }
  .people button:hover,
  .people button[aria-pressed='true'] {
    background: var(--glass-2);
  }
  .people span {
    max-width: 100%;
  }
  .group {
    display: grid;
    gap: var(--s8);
  }
  .links {
    display: grid;
    margin-inline: calc(-1 * var(--s12));
  }
  .links > :global(.button) {
    justify-content: flex-start;
  }
</style>
