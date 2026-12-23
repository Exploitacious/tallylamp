<script lang="ts">
  import type { Profile } from '../lib/api';
  import { Icon } from '../lib/ui';

  interface Props {
    profile: Pick<Profile, 'name' | 'color'> & { hasPin?: boolean };
    /** In rem. */
    size?: number;
  }
  let { profile, size = 2 }: Props = $props();
</script>

<span class="face" data-hue={profile.color} style:--size="{size}rem" aria-hidden="true">
  <span class={['initial', { big: size > 4 }]}>{profile.name.trim().slice(0, 1).toUpperCase() || '?'}</span>
  {#if profile.hasPin && size > 4}<span class="pin"><Icon name="lock" size={1.25} /></span>{/if}
</span>

<style>
  .face {
    position: relative;
    display: grid;
    place-items: center;
    flex: none;
    width: var(--size);
    height: var(--size);
    border-radius: calc(var(--size) * 0.3);
    corner-shape: squircle;
    background: var(--mark);
    color: var(--on-ink);
  }
  .initial {
    font-size: calc(var(--size) * 0.46); /* tokens-ok: drawn to its box */
    line-height: 1;
    font-weight: 680;
    font-stretch: 118%;
  }
  .pin {
    position: absolute;
    right: 0.5rem;
    bottom: 0.5rem;
  }
</style>
