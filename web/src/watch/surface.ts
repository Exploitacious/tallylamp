import { session } from '../lib/api';
import { clockTime } from '../lib/format/time';
import { player } from '../lib/player';
import { router } from '../router';
import { stage } from './stage.svelte';
import type { Touches } from './gestures';

/** What a finger or the mouse on the picture does. */
let sped = false;

/** Goes some seconds back or ahead and shows it; running into an end is said, not passed over in silence. */
export function skipBy(by: number): void {
  if (!by) return;
  const end = player.skip(by);
  if (!end) return stage.skipped(by);
  const live = player.live;
  const first = live && clockTime(live.windowStart, session.prefs.clock24);
  stage.say({
    kind: 'say',
    say:
      end > 0
        ? player.growing
          ? 'This is live'
          : 'This is the end'
        : first
          ? `This goes back to ${first}`
          : 'This is the start',
  });
}
export const skip = (side: -1 | 1): void => skipBy(side < 0 ? -session.prefs.skipBack : session.prefs.skipAhead);
export function playPause(): void {
  const going = player.status === 'playing' || player.status === 'waiting';
  player.toggle();
  stage.say({ kind: going ? 'pause' : 'play' });
}
export function louder(by: number): void {
  if (!player.volumeSettable) return;
  player.setVolume((player.muted ? 0 : player.volume) + by);
  stage.say({ kind: 'volume', level: player.volume });
}
/** Out of the player and into the small picture, or away when nothing is on. */
export const leave = () => router.back();

export const onPicture: Touches = {
  tap() {
    if (stage.stacked) return;
    if (stage.deck.shown) stage.deck.hide();
    else stage.deck.poke();
  },
  skip,
  middle: playPause,
  hold(on) {
    if (on && (!player.canSpeed || player.status !== 'playing')) return false;
    if (on === sped) return true;
    sped = on;
    if (on) {
      navigator.vibrate?.(8);
      player.setRate(2);
      stage.say({ kind: 'say', say: 'Twice the speed' });
    } else player.setRate(1);
    return true;
  },
  pull: (px) => (player.pull = px),
  drop(meant) {
    if (!meant) {
      player.pull = 0;
      return;
    }
    leave();
  },
  pinch(bigger) {
    player.setShape(bigger ? 'fill' : 'fit');
    stage.say({ kind: 'say', say: bigger ? 'Fills the screen' : 'All of the picture' });
  },
  click: () => !player.justHeard && playPause(),
  doubleClick: () => void player.toggleFull(),
  wheel: (by) => louder(by * 0.05),
};
