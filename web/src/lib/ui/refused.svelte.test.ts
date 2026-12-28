// @vitest-environment happy-dom
/** What a switch or a choice shows is what was pressed until the server has answered; then what it is bound to counts again. */
import { flushSync, mount, tick, unmount } from 'svelte';
import { afterAll, afterEach, describe, expect, it } from 'vitest';
import { menu } from './menu.svelte';
import Select from './Select.svelte';
import Switch from './Switch.svelte';

let close: () => void = () => undefined;
afterEach(() => {
  close();
  document.body.innerHTML = '';
});
// A closed menu gives up its history entry a moment later: not after the test's page is gone.
afterAll(() => new Promise((done) => setTimeout(done, 100)));
async function settle() {
  flushSync();
  await tick();
  await new Promise((done) => setTimeout(done, 0));
  flushSync();
}

describe('a write that is refused', () => {
  for (const taken of [true, false])
    it(`${taken ? 'leaves' : 'turns back'} a switch that was pressed`, async () => {
      // What the switch is bound to says what the server has once a write is answered.
      const props = $state({
        checked: false,
        label: 'Always first',
        save: async () => {
          props.checked = taken;
          return taken;
        },
      });
      const made = mount(Switch, { target: document.body, props });
      close = () => void unmount(made);
      const button = document.querySelector<HTMLButtonElement>('[role=switch]')!;
      button.click();
      flushSync();
      expect(button.getAttribute('aria-checked'), 'shown at once').toBe('true');
      await settle();
      expect(button.getAttribute('aria-checked')).toBe(String(taken));
    });

  it('shows what the server has when a switch pressed twice is refused twice', async () => {
    const answers: ((taken: boolean) => void)[] = [];
    const made = mount(Switch, {
      target: document.body,
      props: { checked: false, label: 'Always first', save: () => new Promise<boolean>((done) => answers.push(done)) },
    });
    close = () => void unmount(made);
    const button = document.querySelector<HTMLButtonElement>('[role=switch]')!;
    button.click();
    flushSync();
    button.click();
    flushSync();
    for (const answer of answers) {
      answer(false);
      await settle();
    }
    expect(button.getAttribute('aria-checked')).toBe('false');
  });

  it('shows what another device has since set, also when that is what it showed before the press', async () => {
    let answer!: (taken: boolean) => void;
    const made = mount(Switch, {
      target: document.body,
      props: { checked: false, label: 'Always first', save: () => new Promise<boolean>((done) => (answer = done)) },
    });
    close = () => void unmount(made);
    const button = document.querySelector<HTMLButtonElement>('[role=switch]')!;
    button.click();
    flushSync();
    expect(button.getAttribute('aria-checked'), 'shown until answered').toBe('true');
    // Taken, and turned off elsewhere before it was read again: what it is bound to never changed.
    answer(true);
    await settle();
    expect(button.getAttribute('aria-checked')).toBe('false');
  });

  it('shows the choice of a list that another device made since', async () => {
    const options = [
      { value: 'shared', label: 'Shared' },
      { value: 'kid', label: 'A child' },
    ];
    const made = mount(Select, {
      target: document.body,
      props: { value: 'shared', label: 'Who uses this device?', options, save: async () => true },
    });
    close = () => (menu.close(), void unmount(made));
    await settle();
    document.querySelector<HTMLButtonElement>('button.value')!.click();
    flushSync();
    menu.now!.items.find((i) => i?.label === 'A child')!.run!();
    await settle();
    expect(document.querySelector('.value')!.textContent!.trim()).toBe('Shared');
  });

  it('brings the old choice of a list back', async () => {
    const options = [
      { value: 'shared', label: 'Shared' },
      { value: 'kid', label: 'A child' },
    ];
    let answer!: (taken: boolean) => void;
    const made = mount(Select, {
      target: document.body,
      props: {
        value: 'shared',
        label: 'Who uses this device?',
        options,
        save: () => new Promise<boolean>((done) => (answer = done)),
      },
    });
    close = () => (menu.close(), void unmount(made));
    const shown = () => document.querySelector('.value')!.textContent!.trim();
    await settle(); // the list opens by the button, which has to be there
    document.querySelector<HTMLButtonElement>('button.value')!.click();
    flushSync();
    menu.now!.items.find((i) => i?.label === 'A child')!.run!();
    await settle();
    expect(shown()).toBe('A child');
    answer(false);
    await settle();
    expect(shown()).toBe('Shared');
  });
});
