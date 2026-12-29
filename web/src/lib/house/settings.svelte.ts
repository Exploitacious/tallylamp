import { ApiError, data, notices, type House } from '../api';
import { later } from '../api/later';

/**
 * The household's settings, changed one thing at a time: shown at once, sent, and taken back with a sentence when the server
 * refuses. Used by first run and by Settings.
 */
class HouseSettings {
  /** What is on screen before the server has agreed. */
  #over = $state.raw<Partial<House>>({});
  #turn = 0;
  saving = $state(false);

  get answer() {
    return data.house();
  }
  get now(): House | undefined {
    const had = this.answer.data;
    return had && { ...had, ...this.#over };
  }

  async set(change: Partial<House>): Promise<boolean> {
    // What says what is there already is no change, and is not written.
    const has = this.now;
    if (has && Object.entries(change).every(([k, v]) => JSON.stringify(has[k as keyof House]) === JSON.stringify(v)))
      return true;
    const turn = ++this.#turn;
    this.#over = { ...this.#over, ...change };
    this.saving = true;
    try {
      const saved = await later.saveHouse(change);
      // Saved in the order they were pressed (turns.ts): a later one that is refused goes back to this.
      this.answer.patch(() => saved);
      if (turn === this.#turn) this.#over = {};
      return true;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      if (turn === this.#turn) this.#over = {};
      notices.fail(err);
      return false;
    } finally {
      if (turn === this.#turn) this.saving = false;
    }
  }
}
export const houseSettings = new HouseSettings();
