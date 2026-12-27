import { notices, session } from '../lib/api';
import { later } from '../lib/api/later';
import { beforeWords } from '../lib/format/before';
import { player, type Shape, type SleepChoice } from '../lib/player';
import { keys } from '../lib/focus';
import { clock } from '../lib/clock.svelte';
import { span } from '../lib/format/time';
import { menu, type MenuItems } from '../lib/ui';
import { look } from '../lib/look.svelte';
import { stage } from './stage.svelte';

/** Everything about playing that is not needed every evening, behind one button, each with what it is set to. */
const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];
const speed = (r: number) => (r === 1 ? 'Normal' : `${r} times`);

const SHAPES: { value: Shape; label: string; note: string }[] = [
  { value: 'fit', label: 'All of the picture', note: 'Dark at the edges when the shapes differ' },
  { value: 'fill', label: 'Fill the screen', note: 'Cuts a little off at the edges' },
  { value: 'stretch', label: 'Stretch to the edges', note: 'Nothing is cut, faces may look wide' },
  { value: 'old', label: 'Old TV, 4:3', note: 'For old shows that a channel sends pulled wide' },
];
const shape = () => SHAPES.find((s) => s.value === player.shape) ?? SHAPES[0]!;

const SLEEPS: { value: SleepChoice; label: string }[] = [
  { value: 'off', label: 'Off' },
  { value: 15, label: '15 minutes' },
  { value: 30, label: '30 minutes' },
  { value: 45, label: '45 minutes' },
  { value: 60, label: '1 hour' },
  { value: 90, label: '1 hour 30 minutes' },
];
const sleeping = () => {
  const { choice, left } = player.sleep;
  if (choice === 'off') return 'Off';
  if (choice === 'end') return 'When this ends';
  return left === undefined ? `${choice} min` : `${span(left)} left`;
};

export function shapeMenu(at: Element): void {
  menu.open(
    SHAPES.map((s) => ({
      label: s.label,
      note: s.note,
      checked: s.value === player.shape,
      run: () => player.setShape(s.value),
    })),
    { at, title: 'Picture shape' },
  );
}
export function speedMenu(at: Element): void {
  menu.open(
    SPEEDS.map((r) => ({ label: speed(r), checked: r === player.rate, run: () => player.setRate(r) })),
    { at, title: 'Speed' },
  );
}
export function sleepMenu(at: Element): void {
  const ends = player.isLive ? player.program : player.duration ? true : undefined;
  menu.open(
    [
      ...SLEEPS,
      ends && {
        value: 'end' as const,
        label: player.isLive && player.program ? `When ${player.program.t} ends` : 'When this ends',
      },
    ]
      .filter((s) => !!s)
      .map((s) => ({ label: s.label, checked: s.value === player.sleep.choice, run: () => player.sleep.set(s.value) })),
    { at, title: 'Sleep timer' },
  );
}

export function moreMenu(at: Element, helped: () => void): void {
  void clock.now();
  const was = player.session?.before;
  const back = was && beforeWords(was, session.screen?.name, clock.now(), session.prefs.clock24);
  const items: MenuItems = [
    was &&
      back && {
        label: back.label,
        icon: 'back',
        note: back.note.replace(/^w/, 'W'),
        run: () => void player.seek(was.pos),
      },
    player.canSpeed && { label: 'Speed', icon: 'speed', note: speed(player.rate), run: () => speedMenu(at) },
    { label: 'Picture shape', icon: 'shape', note: shape().label, run: () => shapeMenu(at) },
    { label: 'Sleep timer', icon: 'moon', note: sleeping(), run: () => sleepMenu(at) },
    player.nightPossible && {
      label: 'Night sound',
      icon: 'audio',
      note: player.nightSound ? 'On: quiet voices up, loud noises down' : 'Off',
      run: () => void player.setNight(!player.nightSound),
    },
    null,
    player.session && {
      label: 'Second picture',
      icon: 'pip',
      note: 'Something in the house, in a corner',
      run: () => (stage.panel = 'second'),
    },
    !session.kid && {
      label: 'Watch privately',
      icon: 'lock',
      note: session.screen?.private ? 'On: nothing is written down' : 'Off',
      run: () => void privately(!session.screen?.private),
    },
    !session.kid &&
      player.session && {
        label: 'Open in another app',
        icon: 'outside',
        note: 'VLC, or anything that plays an address',
        run: () => void import('./outside/outside').then((m) => m.open()),
      },
    {
      label: 'Other screens',
      icon: 'tv',
      note: 'Play this there, or bring theirs here',
      run: () => (stage.panel = 'screens'),
    },
    { label: 'What the picture really is', icon: 'info', hint: 'i', run: () => (stage.nerd = !stage.nerd) },
    {
      label: look.touch && !look.tv ? 'Gestures and keys' : 'Keys',
      icon: look.touch && !look.tv ? 'help' : 'keyboard',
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
      on ? 'Watching privately on this screen until you turn it off.' : 'What plays next is written down again.',
      {
        kind: 'good',
      },
    );
  } catch (err) {
    notices.fail(err);
  }
}
