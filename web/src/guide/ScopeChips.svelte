<script lang="ts">
  import { data } from '../lib/api';
  import { slice } from '../lib/guide/scopes.svelte';
  import { Chips, IconButton, menu } from '../lib/ui';

  interface Props {
    value: string;
    onpick: (id: string) => void;
  }
  let { value, onpick }: Props = $props();
  const scopes = data.scopes();
  const parts = $derived(slice(scopes.data ?? []));
  const chips = $derived(
    [...parts.mine, ...parts.lists, ...parts.kinds, ...parts.countries]
      // A group picked from the menu has to be seen to be left again.
      .concat(parts.groups.filter((s) => s.id === value))
      .map((s) => ({ value: s.id, label: s.name, hue: s.hue, icon: s.id === 'fav' ? ('starOn' as const) : undefined })),
  );
  function groups(e: MouseEvent) {
    menu.open(
      parts.groups.map((s) => ({ label: s.name, checked: s.id === value, run: () => onpick(s.id) })),
      { at: e.currentTarget as Element, title: 'All provider groups' },
    );
  }
</script>

<div class="line">
  <div class="chips-box"><Chips label="Channels" {chips} {value} onchange={onpick} /></div>
  {#if parts.groups.length}<IconButton icon="more" label="All provider groups" onclick={groups} />{/if}
</div>

<style>
  .line {
    display: flex;
    align-items: center;
    min-width: 0;
    padding-right: var(--s8);
  }
  .chips-box {
    flex: 1;
    min-width: 0;
    padding-left: var(--gutter);
    overflow: hidden;
    /* What goes on under the edge fades there; the space after the last chip is as wide. */
    -webkit-mask-image: linear-gradient(to right, var(--video) calc(100% - 1.25rem), transparent);
    mask-image: linear-gradient(to right, var(--video) calc(100% - 1.25rem), transparent);
  }
  .line :global(.chips) {
    margin-right: 0;
  }
</style>
