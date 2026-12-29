import { notices, session } from '../lib/api';
import { later } from '../lib/api/later';
import { beforeWords } from '../lib/format/before';
import { player, type Shape, type SleepChoice } from '../lib/player';
import { keys } from '../lib/focus';
import { clock } from '../lib/clock.svelte';
import { duration, span } from '../lib/format/time';
import { menu, type MenuItems } from '../lib/ui';
import { look } from '../lib/look.svelte';
import { stage } from './stage.svelte';

/** Everything about playing that is not needed every evening, behind one button, each with what it is set to. */
const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];
const speed = (r: number) => (r === 1 ? 'Normal' : `${r}x`);

const SHAPES: { value: Shape; label: string; note: string }[] = [
  { value: 'fit', label: 'Fit to screen', note: 'Shows the whole picture. Black bars may appear.' },
  { value: 'fill', label: 'Fill and crop', note: 'Crops the edges to fill the screen.' },
  { value: 'stretch', label: 'Stretch', note: 'Fills the screen without cropping. Shapes may look wide.' },
  { value: 'old', label: '4:3', note: 'Fixes older shows that are stretched wide.' },
];
const shape = () => SHAPES.find((s) => s.value === player.shape) ?? SHAPES[0]!;

const SLEEPS: { value: SleepChoice; label: string }[] = [
  { value: 'off', label: 'Off' },
  ...([15, 30, 45, 60, 90] as const).map((value) => ({ value, label: duration(value) })),
];
const sleeping = () => {
  const { choice, left } = player.sleep;
  if (choice === 'off') return 'Off';
  if (choice === 'end') return 'When this ends';
  return left === undefined ? duration(choice) : `${span(left)} left`;
};

export function shapeMenu(at: Element): void {
  menu.open(
    SHAPES.map((s) => ({
      label: s.label,
      note: s.note,
      checked: s.value === player.shape,
      run: () => player.setShape(s.value),
    })),
    { at, title: 'Aspect ratio' },
  );
}
export function speedMenu(at: Element): void {
  menu.open(
    SPEEDS.map((r) => ({ label: speed(r), checked: r === player.rate, run: () => player.setRate(r) })),
    { at, title: 'Playback speed' },
  );
}
/** For a line about `what` plays: not so once that is another. */
function still(what: () => string | undefined): () => string | undefined {
  const had = what();
  return () => (what() === had ? undefined : 'Something else is playing now.');
}
export function sleepMenu(at: Element): void {
  const ends = player.isLive ? player.program : player.duration ? true : undefined;
  const moved = still(() => `${player.target?.key} ${player.isLive ? player.program?.s : ''}`);
  menu.open(
    [
      ...SLEEPS,
      ends && {
        value: 'end' as const,
        label: player.isLive && player.program ? `When ${player.program.t} ends` : 'When this ends',
      },
    ]
      .filter((s) => !!s)
      .map((s) => ({
        label: s.label,
        checked: s.value === player.sleep.choice,
        moved: s.value === 'end' ? moved : undefined,
        run: () => player.sleep.set(s.value),
      })),
    { at, title: 'Sleep timer' },
  );
}

export function moreMenu(at: Element, helped: () => void): void {
  void clock.now();
  const was = player.session?.before;
  const back = was && beforeWords(was, session.screen?.name, clock.now(), session.prefs.clock24);
  const [night, unseen] = [player.nightSound, !!session.screen?.private];
  const items: MenuItems = [
    was &&
      back && {
        label: back.label,
        icon: 'back',
        note: back.note.replace(/^w/, 'W'),
        moved: still(() => player.target?.key),
        run: () => void player.seek(was.pos),
      },
    player.canSpeed && { label: 'Playback speed', icon: 'speed', note: speed(player.rate), run: () => speedMenu(at) },
    { label: 'Aspect ratio', icon: 'shape', note: shape().label, run: () => shapeMenu(at) },
    { label: 'Sleep timer', icon: 'moon', note: sleeping(), run: () => sleepMenu(at) },
    player.nightPossible && {
      label: 'Night mode',
      icon: 'audio',
      note: night ? 'On: quiet and loud sounds are closer' : 'Off',
      run: () => void player.setNight(!night),
    },
    null,
    player.session && {
      label: 'Second video',
      icon: 'pip',
      note: 'Watch another video in a corner',
      run: () => (stage.panel = 'second'),
    },
    !session.kid && {
      label: 'Private viewing',
      icon: 'lock',
      note: unseen ? 'On: nothing is added to history' : 'Off',
      run: () => void privately(!unseen),
    },
    !session.kid &&
      player.session && {
        label: 'Open in another app',
        icon: 'outside',
        note: 'VLC, or any app that plays a stream URL',
        run: () => void import('./outside/outside').then((m) => m.open()),
      },
    {
      label: 'Other devices',
      icon: 'tv',
      note: "Send this to another device, or watch what's playing there",
      run: () => (stage.panel = 'screens'),
    },
    { label: 'Playback statistics', icon: 'info', hint: 'i', run: () => (stage.nerd = !stage.nerd) },
    // A remote has no corner to close it in, and may have no button for it.
    look.remote && {
      label: 'Stop',
      icon: 'stop',
      moved: still(() => player.target?.key),
      run: () => void player.stop(),
    },
    {
      label:
        look.touch && !look.remote ? 'Gestures and shortcuts' : look.remote ? 'Remote buttons' : 'Keyboard shortcuts',
      icon: look.touch && !look.remote ? 'help' : 'keyboard',
      hint: '?',
      run: helped,
    },
  ];
  menu.open(items, { at, title: 'More' });
}
export const help = () => void keys.run('help');

/** The switch holds until it is turned off; what plays now is private from here on. */
async function privately(on: boolean): Promise<void> {
  try {
    await later.private(on);
    await session.refresh();
    notices.say(
      on
        ? 'Private viewing is on for this device until you turn it off.'
        : 'Private viewing is off. History is saved again.',
      {
        kind: 'good',
      },
    );
  } catch (err) {
    notices.fail(err);
  }
}
