import { existsSync, readdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

export const bin = path.join(os.tmpdir(), 'tallylamp-e2e', 'bin');

/** Generated films and pictures, kept between runs because they are slow to make. */
export const mediaCache = process.env.E2E_CACHE ?? path.join(os.homedir(), '.cache', 'tallylamp', 'e2e');

export const panelBin = path.join(bin, 'fakepanel');
export const serverBin = path.join(bin, 'tallylamp');

/** Whether this tree has a server to test. */
export const hasServer =
  existsSync(path.join(root, 'cmd/tallylamp')) &&
  readdirSync(path.join(root, 'cmd/tallylamp')).some((f) => f.endsWith('.go'));
