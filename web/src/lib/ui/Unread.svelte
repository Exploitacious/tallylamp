<script lang="ts">
  import Button from './Button.svelte';
  import EmptyState from './EmptyState.svelte';

  /** A page, a sheet or a part of one that could not be read: why, and the way to ask again. */
  interface Props {
    title?: string;
    why: string;
    busy?: boolean;
    again: () => unknown;
  }
  let { title = "Couldn't load this page", why, busy = false, again }: Props = $props();
</script>

<EmptyState small {title} say={why}>
  <Button {busy} onclick={() => void again()}>Try again</Button>
</EmptyState>
