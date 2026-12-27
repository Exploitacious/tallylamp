/**
 * Whether a change is still on its way to the server. A choice is shown the moment it is made, so without this "saved"
 * and "still saving" would look the same. A refused change is said where it was made, and is never called saved.
 */

/** How long "Saved" stays. */
const SHOWN = 2500;

class Saving {
  #going = $state(0);
  #done = $state(false);
  /** One of those on their way was refused: then nothing is called saved. */
  #refused = false;
  #timer: ReturnType<typeof setTimeout> | undefined;

  get words(): '' | 'Saving…' | 'Saved' {
    return this.#going ? 'Saving…' : this.#done ? 'Saved' : '';
  }

  /** A change has left; call what comes back when the answer is here. */
  start(): (taken: boolean) => void {
    if (!this.#going) this.#refused = false;
    this.#going++;
    this.#done = false;
    clearTimeout(this.#timer);
    return (taken) => {
      this.#going--;
      this.#refused ||= !taken;
      if (this.#going || this.#refused) return;
      this.#done = true;
      this.#timer = setTimeout(() => (this.#done = false), SHOWN);
    };
  }
}

export const saving = new Saving();
