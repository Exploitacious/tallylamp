<script lang="ts">
  import { ApiError, data, notices } from '../../lib/api';
  import { Button, Field, Skeleton, Switch } from '../../lib/ui';
  import Unread from '../../lib/ui/Unread.svelte';
  import { later } from '../../lib/api/later';

  /** The one password that signs a device in. */
  const house = data.house();
  const outside = $derived(house.data?.passwordSetBy);
  let open = $state(false);
  let old = $state('');
  let next = $state('');
  let out = $state(false);
  let busy = $state(false);
  let wrong = $state('');
  const SHORTEST = 8;

  async function save() {
    wrong = '';
    if (next.length < SHORTEST) {
      wrong = `Choose a password of ${SHORTEST} characters or more.`;
      return;
    }
    busy = true;
    try {
      const { signedOut, keys } = await later.changePassword({ old, new: next, signOut: out });
      open = false;
      old = next = '';
      const say = ['Household password changed.'];
      if (signedOut)
        say.push(`${signedOut === 1 ? '1 other device has' : `${signedOut} other devices have`} to sign in again.`);
      if (keys) say.push(`${keys === 1 ? '1 API key was' : `${keys} API keys were`} revoked.`);
      if (say.length === 1) say.push(out ? 'No other devices were signed in.' : 'All devices stay signed in.');
      notices.say(say.join(' '), { kind: 'good', stay: 9000 });
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.code === 'bad_password' ? "That isn't the current password." : err.message;
    } finally {
      busy = false;
    }
  }
</script>

<!-- Where it is set says whether it can be changed here at all. -->
{#if !house.data && house.error}
  <Unread
    title="Couldn't load the password setting"
    why={house.error.message}
    busy={house.busy}
    again={() => house.refresh()}
  />
{:else if !house.data}
  <Skeleton w="12rem" />
{:else if outside}
  <p class="t-body">
    The password is set where the server is started ({outside}). Change it there, then restart Tallylamp.
  </p>
{:else if open}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      void save();
    }}
  >
    <Field bind:value={old} type="password" label="Current password" autocomplete="current-password" data-autofocus />
    <Field
      bind:value={next}
      type="password"
      label="New password"
      autocomplete="new-password"
      hint="At least {SHORTEST} characters. A few words are easier to type with a remote than symbols."
    />
    <Switch
      checked={out}
      label="Sign out all other devices"
      note="They have to sign in with the new password. API keys for integrations such as Home Assistant are revoked too."
      onchange={(on) => (out = on)}
    />
    {#if wrong}<p class="t-label wrong" role="alert">{wrong}</p>{/if}
    <div>
      <Button kind="primary" type="submit" {busy}>Change password</Button>
      <Button kind="quiet" onclick={() => ((open = false), (wrong = ''))}>Cancel</Button>
    </div>
  </form>
{:else}
  <div><Button icon="lock" onclick={() => (open = true)}>Change household password</Button></div>
{/if}

<style>
  form {
    display: grid;
    gap: var(--s16);
    max-width: 26rem;
  }
  div {
    display: flex;
    gap: var(--s8);
  }
  .wrong {
    color: var(--warn);
  }
</style>
