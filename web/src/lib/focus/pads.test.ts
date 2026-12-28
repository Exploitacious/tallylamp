import { expect, it, vi } from 'vitest';
import { watchPads } from './pads';

it('presses for a gamepad what a remote would', async () => {
  const buttons = Array.from({ length: 16 }, (_, i) => ({ pressed: i === 13 }));
  Object.assign(navigator, { getGamepads: () => [{ buttons, axes: [0, 0] }] });
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  const press = vi.fn();
  const stop = watchPads(press);
  dispatchEvent(new Event('gamepadconnected'));
  await vi.waitFor(() => expect(press).toHaveBeenCalledWith('ArrowDown', false));
  stop();
});
