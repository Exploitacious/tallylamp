<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import IconButton from './IconButton.svelte';
  import type { IconName } from './icons';

  interface Props extends Omit<HTMLInputAttributes, 'value' | 'size'> {
    value: string;
    /** Always there; `quiet` keeps it for screen readers only. */
    label: string;
    quiet?: boolean;
    icon?: IconName;
    /** A sentence under the field. `error` replaces it. */
    hint?: string | undefined;
    error?: string | undefined;
    /** Shows a button that empties the field. */
    clear?: boolean;
    el?: HTMLInputElement | undefined;
    trailing?: Snippet;
  }
  let {
    value = $bindable(),
    label,
    quiet = false,
    icon,
    hint,
    error,
    clear = false,
    el = $bindable(),
    trailing,
    class: more,
    ...rest
  }: Props = $props();
  const uid = $props.id();
</script>

<div class={['field', more]}>
  <label class={['t-label', { vh: quiet }]} for={uid}>{label}</label>
  <div class={['box', { bad: error }]}>
    {#if icon}<span class="lead"><Icon name={icon} size={1.25} /></span>{/if}
    <input
      bind:this={el}
      bind:value
      id={uid}
      class="t-value"
      type="text"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      aria-invalid={error ? 'true' : undefined}
      aria-describedby={error || hint ? `${uid}-d` : undefined}
      {...rest}
    />
    {#if clear && value}
      <IconButton
        icon="close"
        label="Clear"
        size="s"
        onclick={() => {
          value = '';
          el?.focus();
        }}
      />
    {/if}
    {@render trailing?.()}
  </div>
  {#if error || hint}
    <p id="{uid}-d" class={['t-small', error ? 'error' : 'ink-2']}>{error || hint}</p>
  {/if}
</div>

<style>
  .field {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.375rem;
  }
  .box {
    display: flex;
    align-items: center;
    min-height: var(--control);
    border-radius: var(--round);
    background: var(--glass-2);
    color: var(--ink-1);
  }
  .box:hover {
    background: var(--glass-3);
  }
  .box:focus-within {
    outline: var(--focus) solid var(--ink-1);
    outline-offset: 0;
  }
  .lead {
    display: grid;
    place-items: center;
    padding-left: var(--s12);
    color: var(--ink-2);
  }
  input {
    flex: 1;
    min-width: 0;
    align-self: stretch;
    padding: 0 var(--s12);
    border: 0;
    background: none;
    outline: none !important;
    appearance: none;
  }
  input:disabled {
    color: var(--ink-2);
    cursor: default;
  }
  .lead + input {
    padding-left: var(--s8);
  }
  input::placeholder {
    color: var(--ink-3);
    opacity: 1;
  }
  .box:hover input::placeholder {
    color: var(--ink-2);
  }
  input::-webkit-search-cancel-button {
    display: none;
  }
  .bad {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .error {
    color: var(--ink-1);
  }
  .error::before {
    content: '';
    display: inline-block;
    width: 0.5em;
    height: 0.5em;
    margin-right: 0.5em;
    background: var(--warn);
  }
  /* Large text on a phone: the drawing and the padding would leave room for a few letters of what is typed. */
  @media (max-width: 18rem) {
    .lead {
      display: none;
    }
    input,
    .lead + input {
      padding: 0 var(--s8);
    }
    .box > :global(.ib) {
      max-width: max(44px, 13vw);
    }
  }
  /* A phone or a tablet zooms the page into anything set smaller than this. */
  @media (hover: none) {
    input {
      font-size: max(var(--t-value), 16px); /* tokens-ok: iOS zoom threshold */
    }
  }
</style>
