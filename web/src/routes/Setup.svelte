<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { events, session, wire } from '../lib/api';
  import { focusFirst, keys, scrollMode } from '../lib/focus';
  import CatalogLine from '../lib/house/CatalogLine.svelte';
  import CityPicker from '../lib/house/CityPicker.svelte';
  import { houseSettings as house } from '../lib/house/settings.svelte';
  import { look } from '../lib/look.svelte';
  import { Button, rem, Wordmark } from '../lib/ui';
  import NoticeHost from '../lib/ui/NoticeHost.svelte';
  import Connect from './setup/Connect.svelte';
  import Favorites from './setup/Favorites.svelte';
  import Lineup from './setup/Lineup.svelte';
  import Step from './setup/Step.svelte';

  /**
   * First run: four steps on one page. The server is set up after the first one, and the channels load while the others are
   * answered. A reload in between picks up at step two, and every answer can be changed later in Settings.
   */
  let step = $state(session.state === 'ready' ? 2 : 1);
  let sums = $state<Record<number, string>>({});
  let city = $state<string>();
  let main = $state<HTMLElement>();
  /** Large text on a phone: at display size the app's name is broken in two. */
  const small = $derived(innerWidth < 18 * rem());
  $effect.pre(() => {
    if (session.state === 'ready' && city === undefined && house.now) city = house.now.market;
  });

  onMount(() => {
    const off = [keys.start()];
    if (look.remote) focusFirst(document);
    return () => off.forEach((f) => f());
  });
  // Once the house exists the server tells how the lists are doing.
  $effect(() => (session.state === 'ready' ? wire() : undefined));

  const of = (n: number) => (n === step ? 'now' : n < step ? 'done' : 'later');
  async function go(n: number, sum?: string) {
    if (sum !== undefined) sums[step] = sum;
    step = n;
    await tick();
    const at = main?.querySelector<HTMLElement>('[aria-current=step]');
    at?.scrollIntoView({ block: 'nearest', behavior: scrollMode() });
    if (at && look.remote) focusFirst(at);
  }
  async function saveCity() {
    if (city !== undefined && (await house.set({ market: city }))) void go(4, city || 'No local stations selected');
  }
  function finish() {
    session.settle(false);
    if (events.up) void session.refresh();
  }
  const source = $derived(session.boot?.catalog);
</script>

<main bind:this={main}>
  <aside>
    <Wordmark size={1.5} lamp={session.state === 'ready' && source?.state === 'ready' ? 'free' : 'unknown'} />
    <h1 class="t-{small ? 'title' : 'display'}">Set up Tallylamp</h1>
    <p class="t-body ink-2">Four steps, about two minutes. Everything can be changed later in Settings.</p>
    {#if session.state === 'ready'}<div class="lists"><CatalogLine /></div>{/if}
  </aside>

  <div class="steps">
    <Step n={1} title="Connect your provider" state={of(1)} sum={sums[1] ?? 'Connected'}>
      <Connect ondone={() => void go(2, `Connected. ${session.profile?.name ?? 'You'} is the first profile.`)} />
    </Step>
    <Step n={2} title="Languages and regions" state={of(2)} sum={sums[2]} onchange={() => void go(2)}>
      <Lineup ondone={(sum) => void go(3, sum)} />
    </Step>
    <Step n={3} title="Your city" state={of(3)} sum={sums[3]} onchange={() => void go(3)}>
      <div class="city">
        <p class="t-body ink-2">Choose the city nearest you, for local TV stations.</p>
        <CityPicker value={city ?? ''} onchange={(c) => (city = c)} />
        <div class="do">
          <Button
            kind="primary"
            size="l"
            busy={house.saving}
            data-autofocus
            disabled={!city}
            onclick={() => void saveCity()}
          >
            Next
          </Button>
          <Button kind="quiet" size="l" onclick={() => ((city = ''), void saveCity())}>No local stations</Button>
        </div>
      </div>
    </Step>
    <Step n={4} title="Choose favorite channels" state={of(4)}>
      <Favorites ondone={finish} />
    </Step>
    {#if step > 1 && step < 4}
      <p class="skip"><Button kind="quiet" onclick={finish}>Skip remaining steps</Button></p>
    {/if}
  </div>
</main>
<NoticeHost />

<style>
  main {
    display: grid;
    grid-template-columns: minmax(16rem, 22rem) minmax(0, 42rem);
    justify-content: center;
    gap: var(--s72);
    min-height: 100vh;
    padding: var(--s72) var(--gutter);
  }
  aside {
    position: sticky;
    top: var(--s72);
    display: grid;
    align-content: start;
    gap: var(--s16);
    height: max-content;
  }
  h1 {
    margin-top: var(--s16);
  }
  .lists {
    margin-top: var(--s16);
    padding-top: var(--s16);
    border-top: 1px solid var(--line-1);
  }
  .steps {
    padding-bottom: 30vh;
  }
  .steps > :global(section:first-child) {
    padding-top: 0;
    border: 0;
  }
  .city {
    display: grid;
    gap: var(--s16);
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s8);
  }
  .skip {
    margin-left: calc(-1 * var(--s16));
  }
  /* One column also where large text would leave the steps a narrow strip beside the name. */
  @media (max-width: 999px), (max-width: 50rem) {
    :global(:root:not([data-tv])) main {
      grid-template-columns: minmax(0, 40rem);
      gap: var(--s32);
      padding-block: var(--s24);
    }
    :global(:root:not([data-tv])) aside {
      position: static;
    }
    :global(:root:not([data-tv])) h1 {
      margin-top: var(--s8);
    }
  }
</style>
