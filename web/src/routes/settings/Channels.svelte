<script lang="ts">
  import { untrack } from 'svelte';
  import { Tabs } from '../../lib/ui';
  import { router } from '../../router';
  import Bring from './channels/Bring.svelte';
  import Changed from './channels/Changed.svelte';
  import Groups from './channels/Groups.svelte';
  import Many from './channels/Many.svelte';
  import { landing } from './landing';

  /** The household's channels and groups: what is a chore on a TV is done here, on a phone or a computer. */
  type Part = 'many' | 'groups' | 'changed' | 'bring';
  const PART: Record<string, Part> = { many: 'many', groups: 'groups', changed: 'changed', bring: 'bring' };
  let part = $state<Part>('many');
  // Every time the search leads here, also while the page is already open.
  $effect.pre(() => {
    const at = router.match?.name === 'settings' ? router.match.query.get('at') : null;
    // "groups-own" is a setting on the Groups tab: the part is what stands before the dash.
    part = (at && PART[at.split('-')[0]!]) || untrack(() => part);
  });
</script>

<Tabs
  label="Channels and groups"
  tabs={[
    { value: 'many', label: 'Channels' },
    { value: 'groups', label: 'Groups' },
    { value: 'changed', label: 'Edited' },
    { value: 'bring', label: 'Import' },
  ]}
  value={part}
  onchange={(p) => (part = p)}
/>
<section {@attach landing(part)}>
  {#if part === 'many'}<Many />{:else if part === 'groups'}<Groups />{:else if part === 'changed'}<Changed
    />{:else}<Bring />{/if}
</section>
