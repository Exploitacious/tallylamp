<script lang="ts">
  import { ApiError, data, notices } from '../../lib/api';
  import { Button, Field, Switch } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /** The one password that lets a screen into the house. */
  const outside = $derived(data.house().data?.passwordSetBy);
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
      const say = ['The house has a new password.'];
      if (signedOut)
        say.push(`${signedOut === 1 ? 'One other screen has' : `${signedOut} other screens have`} to sign in again.`);
      if (keys)
        say.push(
          `The ${keys === 1 ? 'key of another program was' : `${keys} keys of other programs were`} taken back.`,
        );
      if (say.length === 1) say.push(out ? 'Nobody else was signed in.' : 'Every screen stays signed in.');
      notices.say(say.join(' '), { kind: 'good', stay: 9000 });
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      wrong = err.code === 'bad_password' ? "That isn't the password the house has now." : err.message;
    } finally {
      busy = false;
    }
  }
</script>

{#if outside}
  <p class="t-body">It is set where the server is started ({outside}). Change it there, and start Tallylamp again.</p>
{:else if open}
  <form
    onsubmit={(e) => {
      e.preventDefault();
      void save();
    }}
  >
    <Field bind:value={old} type="password" label="The password now" autocomplete="current-password" data-autofocus />
    <Field
      bind:value={next}
      type="password"
      label="The new one"
      autocomplete="new-password"
      hint="{SHORTEST} characters or more. A few words are easier to type on a TV than signs."
    />
    <Switch
      checked={out}
      label="Sign all other screens out"
      note="For when somebody has it who should not. Each of them asks for the new one. The keys of other programs, such as Home Assistant, are taken back too."
      onchange={(on) => (out = on)}
    />
    {#if wrong}<p class="t-label wrong" role="alert">{wrong}</p>{/if}
    <div>
      <Button kind="primary" type="submit" {busy}>Change it</Button>
      <Button kind="quiet" onclick={() => ((open = false), (wrong = ''))}>Leave it</Button>
    </div>
  </form>
{:else}
  <div><Button icon="lock" onclick={() => (open = true)}>Change the house password</Button></div>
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
