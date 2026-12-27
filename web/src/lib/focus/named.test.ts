import { describe, expect, it } from 'vitest';
import { named } from './named';

describe('the name under the button in focus', () => {
  it('follows the button when it changes what it does', async () => {
    const button = document.createElement('button');
    button.setAttribute('aria-label', 'Pause');
    const said: string[] = [];
    const stop = named(button, (n) => said.push(n));
    button.setAttribute('aria-label', 'Play');
    await new Promise((done) => setTimeout(done));
    stop();
    button.setAttribute('aria-label', 'Pause');
    await new Promise((done) => setTimeout(done));
    expect(said).toEqual(['Pause', 'Play']);
  });
});
