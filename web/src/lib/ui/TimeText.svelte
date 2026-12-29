<script lang="ts">
  import { session } from '../api/stores.svelte';
  import { clock } from '../clock.svelte';
  import { ago, around, clockRange, clockTime, left, span, when } from '../format/time';

  interface Props {
    /** Unix seconds. */
    at: number;
    /** The end, for `range` and `left`. */
    to?: number | undefined;
    /**
     * clock: 8:30 PM. range: 8:00 to 9:30 PM. when: Tomorrow 8:30 PM. around: in 42 minutes, Started 5 minutes ago.
     * ago: 5 minutes ago. left: 18 minutes left. span: 1 hour 30 minutes.
     */
    as?: 'clock' | 'range' | 'when' | 'around' | 'ago' | 'left' | 'span';
  }
  let { at, to = at, as = 'clock' }: Props = $props();
  const h24 = $derived(session.prefs.clock24);
  const text = $derived.by(() => {
    switch (as) {
      case 'clock':
        return clockTime(at, h24);
      case 'range':
        return clockRange(at, to, h24);
      case 'span':
        return span(to - at);
      case 'when':
        return when(at, clock.minute, h24);
      case 'around':
        return around(at, clock.minute, h24);
      case 'ago':
        return ago(at, clock.minute);
      case 'left':
        return left(to - clock.minute);
    }
  });
</script>

<time class="num" datetime={new Date(at * 1000).toISOString()}>{text}</time>
