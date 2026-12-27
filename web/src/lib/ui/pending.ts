/**
 * The writes of a sheet that are still on their way. Its Sheet asks `settle` before it closes: it waits for them, and one the
 * server refuses keeps the sheet with what was typed. What had been refused before, and was said then, holds nothing up.
 */
export class Pending {
  #going = new Set<Promise<boolean>>();

  /** `write` answers false when the server did not take it. */
  track(write: Promise<boolean>): Promise<boolean> {
    this.#going.add(write);
    const done = () => void this.#going.delete(write);
    void write.then(done, done);
    return write;
  }

  /** True at once when nothing is on its way, so that closing is then immediate. */
  settle = (): true | Promise<boolean> =>
    this.#going.size ? Promise.all(this.#going).then((all) => all.every(Boolean)) : true;
}
