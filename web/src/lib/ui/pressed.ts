/**
 * A switch or a choice shows what was pressed while its writes are on their way. With the answer to the last of them,
 * `answered`, what it is bound to counts again: the server's, refused or taken, and whatever another device did since.
 */
export function pressed() {
  let open = 0;
  return async (save: () => Promise<boolean>, answered: () => unknown): Promise<void> => {
    open++;
    try {
      await save();
    } finally {
      if (!--open) answered();
    }
  };
}
