import { existsSync } from 'node:fs';
import { homedir } from 'node:os';

/** A Chrome with H.264 and AAC. Playwright's own Chromium has neither, so nothing would play. */
export function chrome() {
  const found = [
    process.env.CHROME,
    `${homedir()}/.local/toolchains/chrome/opt/google/chrome/chrome`,
    '/opt/google/chrome/chrome',
    '/usr/bin/google-chrome',
  ].find((p) => p && existsSync(p));
  if (!found) throw new Error('No Google Chrome found. Set CHROME to its path.');
  return found;
}
