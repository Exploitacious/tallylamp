<script lang="ts" module>
  export { wanted } from './ask';
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import { recover } from '../../lib/focus';
  import Picker from '../../lib/taste/Picker.svelte';
  import { tasteData } from '../../lib/taste/say';
  import { Icon, IconButton } from '../../lib/ui';
  import { little, notNow } from './ask';

  /** A slim card under what they were watching: a few titles to tap, so that Home has something to pick by. */
  const taste = tasteData();
  let open = $state(false);
  /** The sheet stays once it was opened, also when enough was chosen in it to take the card away. */
  let asked = $state(false);
  let away = $state(false);
  const shown = $derived(!away && little(taste.data));

  function choose() {
    asked = true;
    open = true;
  }
  function no() {
    notNow();
    away = true;
    void tick().then(recover);
  }
</script>

{#if shown}
  <!-- The way in is as wide as the page: Down from any card of the row above finds it. -->
  <div class="ask">
    <button type="button" class="in" aria-haspopup="dialog" onclick={choose}>
      <span class="mark"><Icon name="thumb" size={1.5} /></span>
      <span class="words">
        <span class="t-label">Choose titles you like</span>
        <span class="t-small ink-2">Pick a few movies and shows, and Home suggests more.</span>
      </span>
      <span class="go t-label">Choose titles</span>
    </button>
    <IconButton icon="close" label="Not now" onclick={no} />
  </div>
{/if}
<!-- When the card goes away with the last choice, the ring moves on to what stands there. -->
{#if asked}<Picker bind:open onclose={() => setTimeout(recover, 300)} />{/if}

<style>
  .ask {
    display: flex;
    align-items: center;
    gap: var(--s4);
    padding: var(--s8);
    border-radius: var(--sheet);
    background: var(--glass-1);
    box-shadow: inset 0 0 0 1px var(--line-1);
  }
  .in {
    display: flex;
    flex: 1;
    align-items: center;
    gap: var(--s12);
    min-width: 0;
    min-height: var(--control);
    padding: var(--s4) var(--s8);
    border-radius: var(--round);
    text-align: left;
  }
  .mark {
    flex: none;
    color: var(--ink-2);
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  .go {
    display: inline-flex;
    flex: none;
    align-items: center;
    min-height: calc(var(--control) - 0.5rem);
    padding: 0 var(--s12);
    border-radius: var(--round);
    background: var(--glass-2);
  }
  @media (hover: hover) {
    .in:hover .go {
      background: var(--glass-3);
    }
  }
  /* A phone has no room for the word: the whole card is what is pressed. In rem, as large text leaves as little. */
  @media (max-width: 39.9375rem) {
    :global(:root:not([data-tv])) .go {
      display: none;
    }
  }
  /* Large text on a narrow phone: the close button goes above, and the words have the card. */
  @media (max-width: 19rem) {
    .ask {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      justify-items: end;
    }
    .ask > :global(.ib) {
      order: -1;
    }
    .in {
      justify-self: stretch;
    }
    .mark {
      display: none;
    }
  }
</style>
