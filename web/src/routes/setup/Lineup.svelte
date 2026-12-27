<script lang="ts">
  import { notices } from '../../lib/api';
  import { setPrefs } from '../../lib/api/acts';
  import { COMMON_COUNTRIES, COMMON_LANGS, countryName, langName } from '../../lib/format/langs';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Button, Picks, Skeleton, Switch } from '../../lib/ui';
  import { later } from '../../lib/api/later';

  /** Step 2: what the household understands and whose channels it wants. Everything else stays one search away. */
  interface Props {
    ondone: (sum: string) => void;
  }
  let { ondone }: Props = $props();
  const [lang, region] = navigator.language.split('-');
  let langs = $state<string[]>();
  let countries = $state<string[]>();
  let busy = $state(false);

  // A first guess from the browser, on top of what the server suggests.
  $effect.pre(() => {
    const h = house.now;
    if (!h || langs) return;
    langs = [...new Set([lang ?? 'en', ...h.languages])];
    const here = region === 'GB' ? 'UK' : region;
    countries = h.countries.length ? h.countries : [here && COMMON_COUNTRIES.includes(here) ? here : 'US'];
  });
  /** The common ones until the lists have arrived, then what is really there, most first. */
  const merge = (
    found: { id: string; name: string; count: number }[] | undefined,
    common: string[],
    name: (id: string) => string,
  ) => {
    const have = new Set(found?.map((f) => f.id));
    return [
      ...(found ?? []).map((f) => ({ ...f, name: f.name || name(f.id) })),
      ...common.filter((id) => !have.has(id)).map((id) => ({ id, name: name(id) })),
    ];
  };
  const langOptions = $derived(merge(house.now?.languagesFound, COMMON_LANGS, langName));
  const countryOptions = $derived(merge(house.now?.countriesFound, COMMON_COUNTRIES, countryName));

  /** Days of listings from somebody else's server: only when somebody says so. */
  let guides = $state(false);
  async function addGuides() {
    try {
      const { offers } = await later.guides();
      for (const o of offers) if (o.ours) await later.addGuide({ offer: o.id });
    } catch (err) {
      notices.fail(err);
    }
  }
  async function next() {
    if (!langs || !countries) return;
    busy = true;
    const ok = await house.set({ languages: langs, countries });
    busy = false;
    if (!ok) return;
    if (guides) void addGuides();
    setPrefs({ languages: langs });
    ondone(`${langs.map(langName).join(', ')}. Channels from ${countries.map(countryName).join(', ')}.`);
  }
</script>

{#if langs && countries}
  <div class="groups">
    <section>
      <h3 class="t-label">Languages you watch</h3>
      <Picks label="Languages" options={langOptions} value={langs} least={1} few={12} onchange={(v) => (langs = v)} />
    </section>
    <section>
      <h3 class="t-label">Channel countries</h3>
      <Picks
        label="Countries"
        options={countryOptions}
        value={countries}
        least={1}
        few={12}
        onchange={(v) => (countries = v)}
      />
    </section>
    <Switch
      bind:checked={guides}
      label="Add community program guides"
      note="Most providers list only the next few hours. This downloads free public guides for your countries once a day. Others maintain them, so coverage varies. You can change this in Settings."
    />
    <p class="t-body ink-2">These choose what the guide and browse pages show. Search still finds everything.</p>
    <div><Button kind="primary" size="l" {busy} data-autofocus onclick={() => void next()}>Next</Button></div>
  </div>
{:else if house.answer.error}
  <p class="t-body">{house.answer.error.message}</p>
  <Button onclick={() => void house.answer.refresh()}>Try again</Button>
{:else}
  <Skeleton w="70%" /><Skeleton w="50%" />
{/if}

<style>
  .groups {
    display: grid;
    gap: var(--s24);
  }
  section {
    display: grid;
    gap: var(--s8);
  }
</style>
