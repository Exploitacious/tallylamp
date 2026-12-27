<script lang="ts">
  import { COMMON_COUNTRIES, COMMON_LANGS, countryName, langName } from '../../lib/format/langs';
  import CatalogLine from '../../lib/house/CatalogLine.svelte';
  import CityPicker from '../../lib/house/CityPicker.svelte';
  import { houseSettings as house } from '../../lib/house/settings.svelte';
  import { Picks, Select, Skeleton } from '../../lib/ui';
  import Item from './Item.svelte';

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
      These decide what the guide and the shelves show to everybody. Nothing is lost: search finds the rest, and each
      person can add languages of their own.
    </p>
    <Item id="house-languages" title="Languages of the house">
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
          { value: 'ours', label: "Tallylamp's own", note: 'They stay as they are' },
          { value: 'provider', label: "The provider's", note: 'Two channels may have the same' },
        ]}
        onchange={(v) => void house.set({ numbers: v === 'ours' ? '' : v })}
      />
    </Item>
    <Item id="countries" title="Channels from">
      <Picks
        label="Countries"
        options={merge(h.countriesFound, COMMON_COUNTRIES, countryName)}
        value={h.countries}
        least={1}
        few={12}
        onchange={(countries) => void house.set({ countries })}
      />
    </Item>
    <Item id="city" title="Your city" note="Its local stations join your channels.">
      <CityPicker value={h.market} onchange={(market) => void house.set({ market })} />
    </Item>
  </section>
  <section><CatalogLine /></section>
{:else if house.answer.error}
  <p class="t-body">{house.answer.error.message}</p>
{:else}
  <Skeleton w="60%" /><Skeleton w="80%" /><Skeleton w="40%" />
{/if}
