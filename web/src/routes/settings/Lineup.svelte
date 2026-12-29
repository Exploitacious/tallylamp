<script lang="ts">
  import { COMMON_COUNTRIES, COMMON_LANGS, countryName, langName } from '../../lib/format/langs';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import CityPicker from '../../lib/house/CityPicker.svelte';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Picks, Select, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';
  import Unread from '../../lib/ui/Unread.svelte';

  const h = $derived(house.now);
  type Found = { id: string; name: string; count: number }[] | undefined;
  const merge = (found: Found, common: string[], name: (id: string) => string) => {
    const have = new Set(found?.map((f) => f.id));
    return [
      ...(found ?? []).map((f) => ({ ...f, name: f.name || name(f.id) })),
      ...common.filter((id) => !have.has(id)).map((id) => ({ id, name: name(id) })),
    ];
  };
</script>

{#if h}
  <section>
    <p class="t-body ink-2">
      The channels and titles everyone sees by default. Search still finds the rest, and each profile can add its own
      languages.
    </p>
    <Item id="house-languages" title="Default languages">
      <Picks
        label="Languages"
        options={merge(h.languagesFound, COMMON_LANGS, langName)}
        value={h.languages}
        least={1}
        few={12}
        onchange={(languages) => void house.set({ languages })}
      />
    </Item>
    <Item id="numbers">
      <Select
        label="Channel numbers"
        value={h.numbers || 'ours'}
        options={[
          { value: 'ours', label: 'Tallylamp numbers', note: 'Each channel keeps its number.' },
          { value: 'provider', label: 'Provider numbers', note: 'Two channels may share a number.' },
        ]}
        onchange={(v) => void house.set({ numbers: v === 'ours' ? '' : v })}
      />
    </Item>
    <Item id="countries" title="Channel regions">
      <Picks
        label="Countries"
        options={merge(h.countriesFound, COMMON_COUNTRIES, countryName)}
        value={h.countries}
        least={1}
        few={12}
        onchange={(countries) => void house.set({ countries })}
      />
    </Item>
    <Item id="city" title="Local stations" note="Choose a city to add its local stations.">
      <CityPicker value={h.market} onchange={(market) => void house.set({ market })} />
    </Item>
  </section>
  <section><CatalogLine /></section>
{:else if house.answer.error}
  <Unread why={house.answer.error.message} busy={house.answer.busy} again={() => house.answer.refresh()} />
{:else}
  <Skeleton w="60%" /><Skeleton w="80%" /><Skeleton w="40%" />
{/if}
