import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { chooseProfile, signOut } from './api/acts';
import { later } from './api/later';
import { notices, session } from './api/stores.svelte';
import type * as T from './api/types';
import { push } from './push.svelte';

/** Notifications switched on and off while the browser, which asks the person, takes its time. */

/** Every question of the browser's that is still open, oldest first. */
let asked: ((answer: NotificationPermission) => void)[];
/** The subscription the browser has, by its number. */
let held: number | undefined;
let made: number;
let givingBack: (() => void) | undefined;
let slowToGiveBack: boolean;

const subscription = (n: number) => ({
  toJSON: () => ({ endpoint: `https://push.invalid/${n}`, keys: { p256dh: 'k', auth: 'a' } }),
  unsubscribe: () =>
    new Promise<boolean>((done) => {
      const gone = () => {
        if (held === n) held = undefined;
        done(true);
      };
      if (slowToGiveBack) givingBack = gone;
      else gone();
    }),
});
const registration = {
  pushManager: {
    getSubscription: async () => (held === undefined ? null : subscription(held)),
    subscribe: async () => subscription((held = ++made)),
  },
};

const boot = (id: string) => ({ profile: { id, name: id, kind: 'adult' } }) as unknown as T.Boot;
const settle = () => new Promise((done) => setTimeout(done, 0));
const answer = async (say: NotificationPermission = 'granted') => {
  asked.shift()!(say);
  await settle();
};
const said = () => notices.items.map((n) => n.say);
const ON = 'This device now gets notifications, also when Tallylamp is closed.';

beforeEach(() => {
  asked = [];
  held = undefined;
  made = 0;
  givingBack = undefined;
  slowToGiveBack = false;
  vi.stubGlobal('Notification', {
    permission: 'default',
    requestPermission: () => new Promise((done) => asked.push(done)),
  });
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: { ready: Promise.resolve(registration), getRegistration: async () => registration },
  });
  vi.spyOn(later, 'savePush').mockResolvedValue(undefined);
  vi.spyOn(later, 'dropPush').mockResolvedValue(undefined);
  vi.spyOn(later, 'signOut').mockResolvedValue(undefined);
  vi.spyOn(later, 'chooseProfile').mockImplementation(async (r) => boot(r.id));
  vi.spyOn(session, 'leave').mockResolvedValue(undefined);
  vi.spyOn(session, 'apply').mockImplementation((b) => void (session.boot = b));
  session.boot = boot('sam');
  notices.items = [];
});
afterEach(() => {
  session.boot = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, 'serviceWorker');
});

describe("the browser's question left unanswered", () => {
  it('holds up neither signing out nor another profile', async () => {
    void push.turnOn();
    void signOut();
    void chooseProfile('ada');
    await settle();
    expect(later.signOut, 'signing out waits for the browser').toHaveBeenCalled();
    expect(later.chooseProfile, 'the other profile waits for the browser').toHaveBeenCalled();
  });

  it('holds up no turning off, and what it is answered later is not sent', async () => {
    const on = push.turnOn();
    const off = push.turnOff();
    await settle();
    expect(later.dropPush, 'turning off waits for the browser').toHaveBeenCalled();
    await answer();
    expect(await on).toBe(false);
    expect(await off).toBe(true);
    expect(later.savePush, 'the older press won').not.toHaveBeenCalled();
    expect(said()).toEqual([]);
  });

  it('answered after the profile changed saves nothing for the next one', async () => {
    const on = push.turnOn();
    await chooseProfile('ada');
    await answer();
    expect(await on).toBe(false);
    expect(later.savePush).not.toHaveBeenCalled();
    expect(said()).toEqual(["Your change wasn't saved, because the profile changed."]);
  });
});

describe('turned off while the turning on is being saved', () => {
  it('is told to the server after it, and only the turning off speaks', async () => {
    let land!: () => void;
    vi.mocked(later.savePush).mockImplementation(() => new Promise<void>((done) => (land = done)));
    void push.turnOn();
    await answer();
    void push.turnOff();
    await settle();
    expect(later.dropPush, 'sent beside the turning on').not.toHaveBeenCalled();
    land();
    await settle();
    expect(later.dropPush).toHaveBeenCalled();
    expect(push.state).toBe('off');
    expect(said()).not.toContain(ON);
  });
});

describe('turned on again while the browser still gives the old subscription back', () => {
  it('saves a new one, not the one that is going', async () => {
    held = made = 1;
    slowToGiveBack = true;
    void push.turnOff();
    await settle();
    const on = push.turnOn();
    await answer();
    givingBack!();
    expect(await on).toBe(true);
    expect(later.savePush).toHaveBeenCalledWith(expect.objectContaining({ endpoint: 'https://push.invalid/2' }));
    expect(said()).toEqual([ON]);
  });
});

describe('turned on again while the turning off is being saved', () => {
  it('keeps the subscription that the turning on saves', async () => {
    held = made = 1;
    let land!: () => void;
    vi.mocked(later.dropPush).mockImplementation(() => new Promise<void>((done) => (land = done)));
    const off = push.turnOff();
    await settle();
    const on = push.turnOn();
    await answer();
    land();
    expect(await off).toBe(true);
    expect(await on).toBe(true);
    expect(held, 'the older press gave it back').toBe(1);
    expect(push.state).toBe('on');
  });
});
