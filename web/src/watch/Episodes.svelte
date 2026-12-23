<script lang="ts">
  import { player } from '../lib/player';
  import { Sheet } from '../lib/ui';
  import EpisodeList from './EpisodeList.svelte';
  import { stage } from './stage.svelte';

  const open = $derived(stage.panel === 'episodes');
  const close = () => stage.panel === 'episodes' && (stage.panel = '');
</script>

<Sheet bind:open={() => open, (v) => !v && close()} title={player.card?.title ?? 'Episodes'} over>
  <EpisodeList onpick={close} />
</Sheet>
