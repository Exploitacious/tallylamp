import { afterEach, expect, it, vi } from 'vitest';
import { keys } from './keys';
import { watchPads } from './pads';

const buttons = Array.from({ length: 16 }, (_, i) => ({ pressed: i === 13 }));
const pads = vi.fn(() => [{ buttons, axes: [0, 0] }]);
Object.assign(navigator, { getGamepads: pads });
vi.spyOn(document, 'hasFocus').mockReturnValue(true);
afterEach(() => pads.mockClear());

it('presses for a gamepad what a remote would', async () => {
  const press = vi.fn();
  const stop = watchPads(press);
  await vi.waitFor(() => expect(press).toHaveBeenCalledWith('ArrowDown', false));
  stop();
});

it('asks for nothing of a gamepad until the browser says that there is one', async () => {
  const press = vi.spyOn(keys, 'press').mockReturnValue(true);
  const stop = keys.start();
  await new Promise((r) => setTimeout(r, 200));
  expect(pads).not.toHaveBeenCalled();
  // The first button somebody presses on it makes the browser say so.
  dispatchEvent(new Event('gamepadconnected'));
  await vi.waitFor(() => expect(press).toHaveBeenCalledWith('ArrowDown', false));
  stop();
  await new Promise((r) => setTimeout(r, 50));
  pads.mockClear();
  dispatchEvent(new Event('gamepadconnected'));
  await new Promise((r) => setTimeout(r, 100));
  expect(pads).not.toHaveBeenCalled();
});
