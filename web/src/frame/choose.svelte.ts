import { ApiError, notices, type Profile } from '../lib/api';
import { chooseProfile } from '../lib/api/acts';

/**
 * Putting a person on this screen. Whether that takes a PIN is the server's to say, because it depends on whose screen this is
 * and who is on it now; so we ask without one first, and show the pad only when it answers that it needs one.
 */
export class Choosing {
  /** Whose turn it is to type a PIN. */
  asking = $state.raw<Profile>();
  busy = $state.raw<string>();
  /** Called when the person is on the screen. */
  #done: () => void;
  constructor(done: () => void = () => undefined) {
    this.#done = done;
  }

  async pick(p: Profile): Promise<void> {
    this.asking = undefined;
    this.busy = p.id;
    try {
      await chooseProfile(p.id);
      this.#done();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'pin_needed') this.asking = p;
      else notices.fail(err);
    } finally {
      this.busy = undefined;
    }
  }
  /** Tries a PIN; returns what was wrong with it. */
  pin = async (pin: string): Promise<string | undefined> => {
    if (!this.asking) return undefined;
    try {
      await chooseProfile(this.asking.id, pin);
      this.asking = undefined;
      this.#done();
      return undefined;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      return err.message;
    }
  };
  stop = () => {
    this.asking = undefined;
  };
}

/** A profile without a PIN of its own can still be behind one: any adult's will do. */
export const pinLabel = (p: Profile) => (p.hasPin ? `${p.name}'s PIN` : "An adult's PIN");
