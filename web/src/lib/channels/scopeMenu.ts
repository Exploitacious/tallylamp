import { data, invalidate, notices, session, type Scope } from '../api';
import { later } from '../api/later';
import { onceSo, read, standsWhile } from '../holds.svelte';
import type { MenuItems } from '../ui';
import { router } from '../../router';

/** The orders of a list of the guide. "" is its own. */
export const SORTS = [
  { value: '', label: 'Default order' },
  { value: 'numbers', label: 'By number' },
  { value: 'name', label: 'By name' },
  { value: 'provider', label: 'Provider order' },
  { value: 'added', label: 'Newest first' },
  { value: 'watched', label: 'Most watched first' },
];

/** True when the server took it; otherwise why not has been said, and nothing else may be. */
async function choose(work: () => Promise<unknown>): Promise<boolean> {
  try {
    await work();
    invalidate('scopes', 'guide', 'library', 'channel', 'home');
    return true;
  } catch (err) {
    notices.fail(err);
    return false;
  }
}

/** What can be done with a list of the guide: how it is sorted, whether it is there, and for adults its lock and its channels. */
export function scopeMenu(s: Scope): MenuItems {
  const own = s.id === 'fav' || s.id === 'recent' || s.id === 'hidden' || s.id.startsWith('list:');
  const locks = !own && s.kind !== 'lineup' && s.kind !== 'personal';
  return [
    ...(own
      ? []
      : SORTS.map((o) => ({
          label: o.label,
          checked: (s.sort ?? '') === o.value,
          // Chosen already by how it is sorted now, which may not be what the menu ticked: nothing is written.
          run: () => {
            const now =
              data
                .scopes()
                .peek()
                ?.find((x) => x.id === s.id) ?? s;
            if ((now.sort ?? '') !== o.value) void choose(() => later.chooseScope(s.id, { sort: o.value }));
          },
        }))),
    !own && null,
    s.id !== 'hidden' && {
      label: 'Hide list',
      icon: 'close' as const,
      run: () =>
        void choose(() => later.chooseScope(s.id, { hidden: true })).then((ok) => {
          if (!ok) return;
          const note = notices.say(`${s.name} is hidden.`, {
            about: [`scope/${s.id}`],
            action: { label: 'Undo', run: () => void choose(() => later.chooseScope(s.id, { hidden: false })) },
          });
          // Shown again from elsewhere.
          const gone = () => read(data.scopes(), (all) => !all.some((x) => x.id === s.id));
          standsWhile(note, onceSo(gone));
        }),
    },
    !session.kid &&
      locks && {
        label: s.lock ? 'Unlock group' : 'Lock group',
        icon: 'lock' as const,
        run: () => void choose(() => later.changeGroup(s.id, { locked: !s.lock })),
      },
    !session.kid && {
      label: 'Select channels',
      icon: 'check' as const,
      run: () => router.go(router.href('settings', { section: 'channels' }, { list: s.id })),
    },
  ];
}
