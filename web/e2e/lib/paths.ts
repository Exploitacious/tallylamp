import { createHash } from 'node:crypto';
import { existsSync, readdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

/**
 * Where the server and the panel of a tree are built. Each tree has its own folder: with one for all, a run in
 * one checkout could start the server that another checkout had just built, and judge the wrong code.
 */
export const binOf = (tree: string) =>
  path.join(os.tmpdir(), 'tallylamp-e2e', `bin-${createHash('sha256').update(tree).digest('hex').slice(0, 8)}`);

export const bin = binOf(root);

/** Generated films and pictures, kept between runs because they are slow to make. */
export const mediaCache = process.env.E2E_CACHE ?? path.join(os.homedir(), '.cache', 'tallylamp', 'e2e');

export const panelBin = path.join(bin, 'fakepanel');
export const serverBin = path.join(bin, 'tallylamp');

/** Whether this tree has a server to test. */
export const hasServer =
  existsSync(path.join(root, 'cmd/tallylamp')) &&
  readdirSync(path.join(root, 'cmd/tallylamp')).some((f) => f.endsWith('.go'));
