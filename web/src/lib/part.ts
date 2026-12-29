import { again } from './again';
import { notices } from './api';
import { loadLatest } from './update';

/**
 * A piece of the app's own code that a page or a sheet needs. When it does not come, that is said, with the way out for a
 * browser that will not ask for it again. `gone` lets go of what waited for it, so that the next press asks anew; false
 * from it says that nothing is lost and nothing is said.
 */
export function part<M>(load: () => Promise<M>, gone?: () => boolean | void): Promise<M> {
  return again(load).catch((err: unknown) => {
    console.warn(err);
    if (gone?.() !== false)
      notices.say('The connection dropped, or a new version just arrived.', {
        kind: 'warn',
        action: { label: 'Load it again', run: () => void loadLatest() },
      });
    return new Promise<never>(() => {}); // its block goes with what asked for it
  });
}
