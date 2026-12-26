<script lang="ts">
  import { Tabs } from '../../lib/ui';
  import { router } from '../../router';
  import Bring from './channels/Bring.svelte';
  import Changed from './channels/Changed.svelte';
  import Groups from './channels/Groups.svelte';
  import Many from './channels/Many.svelte';

  /** The channels and groups of the house: what is a chore on a TV is done here, on a phone or a computer. */
  type Part = 'many' | 'groups' | 'changed' | 'bring';
  const PART: Record<string, Part> = { groups: 'groups', changed: 'changed', bring: 'bring' };
  const at = router.match?.query.get('at') ?? '';
  let part = $state<Part>(PART[at.split('-')[0] ?? ''] ?? 'many');
</script>

<Tabs
  label="Channels and groups"
  tabs={[
    { value: 'many', label: 'Channels' },
    { value: 'groups', label: 'Groups' },
    { value: 'changed', label: 'Changed' },
    { value: 'bring', label: 'From another app' },
  ]}
  value={part}
  onchange={(p) => (part = p)}
/>
<section>
  {#if part === 'many'}<Many />{:else if part === 'groups'}<Groups />{:else if part === 'changed'}<Changed
    />{:else}<Bring />{/if}
</section>
