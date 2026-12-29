/**
 * A piece of the app's own code. A connection that blinks, or a phone or laptop that changes networks, drops whatever is
 * on its way, so what did not come is asked for once more before anybody hears of it.
 */
export function again<M>(load: () => Promise<M>): Promise<M> {
  return load().catch(() => new Promise<void>((done) => setTimeout(done, 600)).then(load));
}
