<script lang="ts">
  import { look } from '../../lib/look.svelte';

  /** Each theme drawn in itself: a small screen with a bar, a row and a line of words. Pressing one puts it on at once. */
  interface Props {
    value: string;
    onchange: (theme: string) => void;
  }
  let { value, onchange }: Props = $props();
  const system = $derived(look.theme === 'light' ? 'light' : 'dark');
  const THEMES = [
    { id: 'auto', name: 'Like the device', note: '' },
    { id: 'dark', name: 'Evening', note: '' },
    { id: 'light', name: 'Daylight', note: '' },
    { id: 'black', name: 'Black', note: 'For OLED screens' },
  ];
  const HUES = ['news', 'sport', 'film', 'kids'];
</script>

{#snippet screen()}
  <span class="bar"><span class="name"></span><span class="who"></span></span>
  <span class="tiles">
    {#each HUES as h (h)}<span data-hue={h}></span>{/each}
  </span>
  <span class="line"></span><span class="line short"></span>
{/snippet}

<div class="themes" role="radiogroup" aria-label="Theme" data-nav="row">
  {#each THEMES as t (t.id)}
    <button type="button" role="radio" aria-checked={value === t.id} onclick={() => onchange(t.id)}>
      <!-- Black is Evening with the glass taken out, so it stands on Evening here too. -->
      <span class="base" data-theme={t.id === 'black' ? 'dark' : undefined} aria-hidden="true">
        <span class="screen" data-theme={t.id === 'auto' ? system : t.id}>
          {@render screen()}
          {#if t.id === 'auto'}
            <span class="half" data-theme={system === 'light' ? 'dark' : 'light'}>{@render screen()}</span>
          {/if}
        </span>
      </span>
      <span class="t-label">{t.name}</span>
      {#if t.note}<span class="t-small ink-2">{t.note}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .themes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
    gap: var(--s16);
  }
  button {
    display: grid;
    align-content: start;
    gap: 0.125rem;
    border-radius: var(--tube);
    corner-shape: squircle;
  }
  button .t-label {
    margin-top: var(--s8);
  }
  .base {
    display: block;
    border-radius: var(--tube);
    corner-shape: squircle;
  }
  .screen {
    position: relative;
    display: grid;
    align-content: start;
    gap: 6%;
    aspect-ratio: 16 / 10;
    padding: 8%;
    border-radius: var(--tube);
    corner-shape: squircle;
    overflow: hidden;
    background: var(--glass-0);
    box-shadow: inset 0 0 0 1px var(--line-2);
  }
  [aria-checked='true'] .base {
    outline: 2px solid var(--ink-1);
    outline-offset: 2px;
  }
  .half {
    position: absolute;
    inset: 0;
    display: grid;
    align-content: start;
    gap: 6%;
    padding: 8%;
    background: var(--glass-0);
    clip-path: polygon(62% 0, 100% 0, 100% 100%, 38% 100%);
  }
  .bar {
    display: flex;
    justify-content: space-between;
  }
  .name {
    width: 34%;
    height: 0.375rem;
    background: var(--ink-1);
  }
  .who {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 2px;
    background: var(--glass-4);
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 4%;
  }
  .tiles span {
    aspect-ratio: 16 / 11;
    border-radius: 3px;
    background: var(--wash);
    box-shadow: inset 0 -2px var(--mark);
  }
  .line {
    width: 78%;
    height: 0.25rem;
    background: var(--ink-2);
  }
  .short {
    width: 52%;
    background: var(--ink-3);
  }
</style>
