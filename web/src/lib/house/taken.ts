import { house, invalidate, notices } from '../api';
import { later } from '../api/later';

/** Gives the line back to the TV it was taken from. What played here is stopped by the server, which keeps its place. */
export async function giveBack(): Promise<void> {
  const { mine, holder } = house.line;
  try {
    const { say } = await later.giveBack(holder);
    if (!mine) notices.say(say, { kind: 'good' }); // the screen it was taken from says so itself
    invalidate('home');
  } catch (err) {
    notices.fail(err);
  }
}

/** What a TV app's device is called from now on; without a name nobody is asked about it again. */
export async function nameDevice(addr: string, name: string): Promise<void> {
  try {
    await later.nameDevice(addr, name);
    house.line = { ...house.line, unnamed: undefined };
    invalidate('house', 'home');
    if (name) notices.say(`It's called ${name} from now on.`, { kind: 'good' });
  } catch (err) {
    notices.fail(err);
  }
}
