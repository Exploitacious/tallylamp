/**
 * What a switch or a choice shows when one of its writes is refused. Its writes are answered in the order they were pressed, so
 * only the last one's refusal moves it, back to what the server last took.
 */
export function pressed<V>() {
  let turn = 0;
  let open = 0;
  let had: V;
  return async (was: V, to: V, save: (v: V) => Promise<boolean>, back: (had: V) => unknown): Promise<void> => {
    if (!open++) had = was;
    const mine = ++turn;
    const taken = await save(to);
    open--;
    if (taken) had = to;
    else if (mine === turn) back(had);
  };
}
