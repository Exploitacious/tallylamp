import { flushSync, mount, unmount } from 'svelte';
import { describe, expect, it } from 'vitest';
import Stepper from '../ui/Stepper.svelte';
import { subtitleSizeStepper } from './choices';

/** The stepper of the subtitle size as it stands at `value`, and what each of its two buttons asks for. */
function at(value: number) {
  const asked: number[] = [];
  const target = document.body.appendChild(document.createElement('div'));
  const stepper = mount(Stepper, { target, props: { ...subtitleSizeStepper, value, onchange: (v) => asked.push(v) } });
  flushSync();
  const said = target.querySelector('output')!.textContent;
  const [less, more] = [...target.querySelectorAll('button')];
  const off = [less!, more!].map((b) => b.getAttribute('aria-disabled') === 'true');
  less!.click();
  more!.click();
  void unmount(stepper);
  target.remove();
  return { said, off, asked };
}

describe('the size of subtitles', () => {
  it('set elsewhere, between two steps, is said as it is and moves to the step beside it', () => {
    expect(at(130)).toEqual({ said: '130%', off: [false, false], asked: [125, 150] });
    expect(at(220)).toEqual({ said: '220%', off: [false, false], asked: [200, 225] });
  });
  it('ends at 50 and at 250, which the server takes', () => {
    expect(at(50)).toEqual({ said: '50%', off: [true, false], asked: [75] });
    expect(at(250)).toEqual({ said: '250%', off: [false, true], asked: [225] });
  });
  it('past an end is not changed by the button that is off', () => {
    expect(at(40)).toEqual({ said: '40%', off: [true, false], asked: [50] });
  });
});
