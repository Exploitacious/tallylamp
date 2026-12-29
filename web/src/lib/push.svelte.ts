import { notices, session } from './api';
import { later } from './api/later';
import { inTurn } from './api/turns';

/**
 * Being told things while Tallylamp is closed on this screen: reminders, and "tell me when it's free". Nothing is asked of the
 * browser before the person presses a button that says so. Loaded only when it is needed.
 *
 * no: this browser can't, or the page came over plain http. home: an iPhone or iPad where it has to be on the Home Screen first.
 * blocked: the browser was told to refuse. kid: not on this screen.
 */
export type Told = 'no' | 'home' | 'blocked' | 'kid' | 'off' | 'on';

const OFFERED = 'tl.push-offered';
const TIMES = 3;

class Push {
  state = $state<Told>();
  /** Looking failed, so there is no answer to wait for. */
  lost = $state.raw<Error>();
  #key = '';
  /** The latest press. The browser takes as long as the person does, and only the press that still stands counts. */
  #press = 0;
  /** The subscription the browser is giving back. */
  #dropping: Promise<unknown> = Promise.resolve();

  /** Where things stand. Asks nobody for anything. */
  async look(): Promise<Told> {
    try {
      this.state = await this.#find();
    } catch (err) {
      this.lost = err as Error;
      throw err;
    }
    this.lost = undefined;
    return this.state;
  }
  async #find(): Promise<Told> {
    if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) {
      const apple =
        /iPhone|iPad/.test(navigator.userAgent) || (navigator.maxTouchPoints > 1 && /Mac/.test(navigator.userAgent));
      return apple && isSecureContext && !matchMedia('(display-mode: standalone)').matches ? 'home' : 'no';
    }
    const reg = await navigator.serviceWorker.getRegistration();
    if (!reg) return 'no';
    const s = await later.push();
    if (!s.key) return 'kid';
    this.#key = s.key;
    if (Notification.permission === 'denied') return 'blocked';
    const sub = await reg.pushManager.getSubscription();
    return s.on && sub && Notification.permission === 'granted' ? 'on' : 'off';
  }

  /**
   * Only from a press: the browser asks the person, and wants to see one. Only what the server is told keeps its turn
   * (turns.ts), so that turning off does not reach it before the turning on it takes back. The browser's question waits in
   * no queue: it may never be answered, and signing out must not wait for it.
   */
  turnOn = async (): Promise<boolean> => {
    const mine = ++this.#press;
    const who = session.profile?.id;
    try {
      if ((await Notification.requestPermission()) !== 'granted') {
        if (mine !== this.#press) return false;
        await this.look();
        notices.say("Notifications are blocked. Allow them for this site in the browser's settings.", {
          kind: 'warn',
          stay: 9000,
        });
        return false;
      }
      const reg = await navigator.serviceWorker.ready;
      await this.#dropping;
      const had = await reg.pushManager.getSubscription();
      const sub = had ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: this.#key }));
      if (mine !== this.#press) return false;
      // The server would give it to whoever is here by now.
      if (session.profile?.id !== who) {
        notices.say("Your change wasn't saved, because the profile changed.", { kind: 'warn' });
        return false;
      }
      const { endpoint, keys } = sub.toJSON();
      const body = { endpoint: endpoint ?? '', key: keys?.p256dh ?? '', auth: keys?.auth ?? '' };
      await inTurn('push', () => later.savePush(body));
      this.state = 'on';
      if (mine === this.#press)
        notices.say('This device now gets notifications, also when Tallylamp is closed.', { kind: 'good' });
      return true;
    } catch (err) {
      if (mine !== this.#press) return false;
      if (err instanceof DOMException)
        notices.say("The browser couldn't set up notifications. Try again in a moment.", { kind: 'warn' });
      else notices.fail(err);
      return false;
    }
  };

  turnOff = async (): Promise<boolean> => {
    const mine = ++this.#press;
    try {
      await inTurn('push', () => later.dropPush());
      const reg = await navigator.serviceWorker.getRegistration();
      const sub = await reg?.pushManager.getSubscription();
      // Turned on again meanwhile: the subscription is that press's now.
      if (mine !== this.#press) return true;
      const gone = Promise.resolve(sub?.unsubscribe());
      this.#dropping = gone.catch(() => undefined); // said below, to whoever turned it off
      await gone;
      this.state = 'off';
      return true;
    } catch (err) {
      notices.fail(err);
      return false;
    }
  };

  /** Right after somebody asked to be told something. Three times, then Settings is the place. */
  async offer(say = "You'll get this while Tallylamp is open on this device."): Promise<void> {
    const times = Number(localStorage.getItem(OFFERED) ?? 0);
    if (times >= TIMES || (await this.look().catch(() => 'no')) !== 'off') return;
    localStorage.setItem(OFFERED, String(times + 1));
    notices.say(say, {
      stay: 12_000,
      action: { label: 'Notify me when closed too', run: () => void this.turnOn() },
    });
  }
}

export const push = new Push();
