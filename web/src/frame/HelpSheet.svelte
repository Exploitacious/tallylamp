<script lang="ts">
  import { keys, type ActionId, type Binding } from '../lib/focus';
  import { keyLabel, KEYWORDS } from '../lib/focus/keywords';
  import { session } from '../lib/api';
  import { look } from '../lib/look.svelte';
  import { KeyHint, Sheet } from '../lib/ui';

  interface Props {
    open: boolean;
  }
  let { open = $bindable() }: Props = $props();

  /** Grouped from the key map itself: what works on the page under this sheet, nearest first. */
  const groups = $derived.by(() => {
    if (!open) return [];
    const by = new Map<string, Binding[]>();
    for (const b of keys.help()) {
      const { group } = KEYWORDS[b.id as ActionId];
      by.set(group, [...(by.get(group) ?? []), b]);
    }
    return [...by];
  });
  /** The buttons of a remote by the names on them, for the keys of the map that are one. */
  const BUTTONS: Record<string, string> = {
    MediaRewind: 'Rewind',
    MediaFastForward: 'Fast forward',
    MediaRecord: 'Record',
    MediaTrackNext: 'Next',
    MediaTrackPrevious: 'Previous',
    ChannelUp: 'Channel up',
    ChannelDown: 'Channel down',
    Guide: 'Guide',
    Info: 'Info',
    Last: 'Last',
    Search: 'Search',
    Subtitle: 'Subtitles',
    ColorRed: 'Red',
    ColorGreen: 'Green',
    ColorYellow: 'Yellow',
    ColorBlue: 'Blue',
    AudioVolumeMute: 'Mute',
  };
  /** In TV mode a remote comes first: the arrows, OK and Back, then what else this page does with its buttons. */
  const remote = $derived.by((): [string, string][] => {
    if (!open || !look.remote) return [];
    const video = keys.active('player');
    const rows: [string, string][] = [
      ['Arrows', video ? 'Move. With the controls hidden: skip, or change channel' : 'Move from one item to the next'],
      ['OK', video ? 'Select. With the controls hidden: show them' : 'Select'],
      ['Long press OK', 'Options for the selected item'],
      ['Back', 'Back, or close what is open'],
      ['Play/Pause', 'Play or pause'],
      ['Stop', 'Stop'],
    ];
    // In the order the keys are answered in, so a button that means two things is said as what it does here.
    for (const b of keys.help()) {
      const name = b.id === 'digit' ? '0 to 9' : b.keys.flatMap((k) => BUTTONS[k] ?? []).join(' or ');
      if (name && !rows.some(([had]) => had === name)) rows.push([name, keyLabel(b.id as ActionId, session.prefs)]);
    }
    return rows;
  });
  const FINGERS = [
    ['Tap', 'Show or hide the controls'],
    ['Double-tap a side', 'Skip; tap again to skip further'],
    ['Double-tap the middle', 'Play or pause'],
    ['Swipe down', 'Minimize the player'],
    ['Pinch', 'Fill the screen, or fit the whole picture'],
    ['Long press', 'Play a movie at 2x speed'],
    ['Drag away from the timeline', 'Seek slowly and precisely'],
    ['Mini player: swipe up or sideways', 'Expand it, or close it'],
  ] as const;
  const fingers = $derived(open && look.touch && !look.remote && keys.active('player'));
  const shown = (b: Binding) =>
    b.id === 'digit'
      ? ['0', '9']
      : b.keys
          .filter((k) => !/^(?:Media|Channel|Color|Back$|Guide$|Info$|Last$|Subtitle$|Search$|Audio)/.test(k))
          .slice(0, 2);
</script>

<Sheet
  bind:open
  title={fingers ? 'Gestures and shortcuts' : look.remote ? 'Remote buttons' : 'Keyboard shortcuts'}
  size={groups.length > 2 ? 'l' : 'm'}
>
  <div class="cols">
    {#if remote.length}
      <section>
        <h3 class="t-head">Remote</h3>
        <dl>
          {#each remote as [button, what] (button)}
            <div class="finger">
              <dt class="t-label">{button}</dt>
              <dd class="t-small">{what}</dd>
            </div>
          {/each}
        </dl>
      </section>
      <h3 class="t-head kb">With a keyboard</h3>
    {/if}
    {#if fingers}
      <section>
        <h3 class="t-head">Touch gestures</h3>
        <dl>
          {#each FINGERS as [how, what] (how)}
            <div class="finger">
              <dt class="t-label">{how}</dt>
              <dd class="t-small">{what}</dd>
            </div>
          {/each}
        </dl>
      </section>
    {/if}
    {#each groups as [name, list] (name)}
      <section>
        <h3 class="t-head">{name}</h3>
        <dl>
          {#each list as b (b.id)}
            <div>
              <dt class="t-label">{keyLabel(b.id as ActionId, session.prefs)}</dt>
              <dd>
                {#each shown(b) as k, i (k)}{#if i > 0}<span class="t-small ink-3">
                      {b.id === 'digit' ? 'to' : 'or'}
                    </span>{/if}<KeyHint keys={k} />{/each}
              </dd>
            </div>
          {/each}
        </dl>
      </section>
    {/each}
  </div>
</Sheet>

<style>
  .cols {
    columns: 18rem;
    column-gap: var(--s32);
  }
  section {
    break-inside: avoid;
    margin-bottom: var(--s24);
  }
  h3 {
    margin-bottom: var(--s4);
  }
  .kb {
    column-span: all;
  }
  dl > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--s16);
    min-height: 2rem;
    box-shadow: 0 1px var(--line-1);
  }
  dt {
    color: var(--ink-2);
  }
  .finger {
    padding: 0.375rem 0;
  }
  .finger dt {
    color: var(--ink-1);
  }
  .finger dd {
    flex: 1;
    justify-content: flex-end;
    text-align: right;
    color: var(--ink-2);
  }
  dd {
    display: flex;
    align-items: center;
    gap: 0.375rem;
    flex: none;
  }
  /* Large text on a narrow phone: what a gesture or a key does stands under it. */
  @media (max-width: 19rem) {
    dl > div,
    dd {
      flex-wrap: wrap;
      column-gap: var(--s8);
    }
    dd {
      flex-shrink: 1;
      min-width: 0;
    }
    dl {
      overflow-wrap: anywhere;
    }
    .finger {
      flex-direction: column;
      align-items: flex-start;
      gap: 0;
    }
    .finger dd {
      text-align: left;
    }
  }
</style>
