import { session, type Taste } from '../../lib/api';
import { dismiss, dismissed } from '../../lib/api/dismissed';
import { tasteData } from '../../lib/taste/say';

/** Below this many films and shows watched, saved or judged there is too little to pick by, and Home may ask. */
export const LITTLE = 5;
const WHAT = 'what-you-like';

export const little = (t: Taste | undefined): boolean => !!t && t.from < LITTLE && t.offer.length > 0;

/** Whether to ask on this screen at all: never a child, never somebody who said no here, only with little to go by. */
export async function wanted(): Promise<boolean> {
  if (session.kid || dismissed(WHAT, session.profile?.id)) return false;
  return little(await tasteData().warm());
}

export const notNow = (): void => dismiss(WHAT, session.profile?.id);
