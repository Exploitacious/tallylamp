import { invalidate, notices, session, type Scope } from '../api';
import { later } from '../api/later';
import type { MenuItems } from '../ui';
import { router } from '../../router';

/** The orders of a list of the guide. "" is its own. */
export const SORTS = [
  { value: '', label: "The list's own order" },
  { value: 'numbers', label: 'By number' },
  { value: 'name', label: 'By name' },
  { value: 'provider', label: 'As the provider has them' },
  { value: 'added', label: 'Newest first' },
  { value: 'watched', label: 'Most watched first' },
];

async function choose(work: () => Promise<unknown>): Promise<void> {
  try {
    await work();
    invalidate('scopes', 'guide', 'library', 'groups', 'channel', 'home');
  } catch (err) {
    notices.fail(err);
  }
}

/** What can be done with a list of the guide: how it is sorted, whether it is there, and for grown-ups its lock and its channels. */
export function scopeMenu(s: Scope): MenuItems {
  const own = s.id === 'fav' || s.id === 'recent' || s.id === 'hidden' || s.id.startsWith('list:');
  const locks = !own && s.kind !== 'lineup' && s.kind !== 'personal';
  return [
    ...(own
      ? []
      : SORTS.map((o) => ({
          label: o.label,
          checked: (s.sort ?? '') === o.value,
          run: () => void choose(() => later.chooseScope(s.id, { sort: o.value })),
        }))),
    !own && null,
    s.id !== 'hidden' && {
      label: 'Hide this list',
      icon: 'close' as const,
      run: () =>
        void choose(() => later.chooseScope(s.id, { hidden: true })).then(() =>
          notices.say(`${s.name} is out of your lists.`, {
            action: { label: 'Undo', run: () => void choose(() => later.chooseScope(s.id, { hidden: false })) },
          }),
        ),
    },
    !session.kid &&
      locks && {
        label: s.lock ? 'Take the lock off' : 'Lock this group',
        icon: 'lock' as const,
        run: () => void choose(() => later.changeGroup(s.id, { locked: !s.lock })),
      },
    !session.kid && {
      label: 'Choose several channels',
      icon: 'check' as const,
      run: () => router.go(router.href('settings', { section: 'channels' }, { list: s.id })),
    },
  ];
}
