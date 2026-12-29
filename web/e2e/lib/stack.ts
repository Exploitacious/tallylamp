import { type ChildProcess, spawn } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { mediaCache, panelBin, serverBin } from './paths.ts';

export const accounts = {
  /** The household password, set up unattended. */
  password: 'e2e-house-password',
  profile: 'Sam',
  adminKey: 'e2e-admin-key',
};

export interface Proc {
  url: string;
  /** Everything it printed, for a failed test. */
  log(): string;
  stop(): Promise<void>;
}

function watch(child: ChildProcess) {
  let text = '';
  const add = (b: Buffer) => {
    text = (text + b.toString()).slice(-200_000);
  };
  child.stdout?.on('data', add);
  child.stderr?.on('data', add);
  const exited = new Promise<void>((resolve) => {
    child.once('exit', () => resolve());
    child.once('error', (e) => {
      text += `\n${e.message}`;
      resolve();
    });
  });
  const stop = async () => {
    if (child.exitCode !== null || child.signalCode !== null) return;
    child.kill('SIGTERM');
    const late = setTimeout(() => {
      text += '\nit did not stop by itself';
      child.kill('SIGKILL');
    }, 12_000);
    await exited;
    clearTimeout(late);
  };
  return { log: () => text, stop, exited };
}

async function until<T>(what: string, ms: number, probe: () => Promise<T | undefined> | T | undefined): Promise<T> {
  const end = Date.now() + ms;
  for (;;) {
    const got = await probe();
    if (got !== undefined) return got;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await new Promise((r) => setTimeout(r, 50));
  }
}

/** A fakepanel with fast timing on a port it picks. Its line is shared the way Dispatcharr shares it (docs/DISPATCHARR.md). */
export async function startPanel(extra: string[] = []): Promise<Proc> {
  const args = ['-fast', '-listen', '127.0.0.1:0', '-cache', mediaCache, '-admin-key', accounts.adminKey];
  const child = spawn(panelBin, [...args, '-share-live', '-limit-outside', ...extra], {
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  const w = watch(child);
  try {
    const url = await until('fakepanel to listen', 20_000, () => {
      if (child.exitCode !== null) throw new Error(`fakepanel exited:\n${w.log()}`);
      return /listening on (http:\/\/\S+)/.exec(w.log())?.[1];
    });
    return { url, log: w.log, stop: w.stop };
  } catch (e) {
    await w.stop();
    throw e;
  }
}

/** E2E_IMAGE=name runs the suite against a container image, held as tightly as deploy/compose.yml holds it. */
const image = process.env.E2E_IMAGE;

function spawnImage(name: string, env: Record<string, string>) {
  const { TALLYLAMP_DATA: _d, TALLYLAMP_MEDIA: _m, PATH: _p, HOME: _h, ...told } = env;
  const args = [
    'run',
    '--rm',
    '--network',
    process.env.E2E_NETWORK ?? 'host',
    '--read-only',
    '--tmpfs',
    '/tmp:size=256m',
  ];
  args.push('--cap-drop', 'ALL', '--security-opt', 'no-new-privileges:true', '--pids-limit', '512');
  for (const [k, v] of Object.entries(told)) args.push('-e', `${k}=${v}`);
  return spawn('docker', [...args, name], { stdio: ['ignore', 'pipe', 'pipe'] });
}

/**
 * The Tallylamp server, set up from the environment against a panel. `bare` leaves everything about the
 * household out of the environment, as for somebody who installs it and opens it in a browser: it shows
 * the first run and prints its setup token. `env` is what a spec tells it besides.
 */
export async function startServer(
  panelUrl: string,
  { bare = false, env: extra = {} }: { bare?: boolean; env?: Record<string, string> } = {},
): Promise<Proc> {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'tallylamp-e2e-server-'));
  const household = {
    TALLYLAMP_PASSWORD: accounts.password,
    TALLYLAMP_PROFILE: accounts.profile,
    TALLYLAMP_SOURCE_URL: panelUrl,
    TALLYLAMP_SOURCE_USERNAME: 'demo',
    TALLYLAMP_SOURCE_PASSWORD: 'demo',
    TALLYLAMP_ENGINE_ADMIN_URL: panelUrl,
    TALLYLAMP_ENGINE_ADMIN_KEY: accounts.adminKey,
    TALLYLAMP_PROVIDER_URL: panelUrl,
    TALLYLAMP_PROVIDER_USERNAME: 'provider',
    TALLYLAMP_PROVIDER_PASSWORD: 'provider',
    TALLYLAMP_TV_USERNAME: 'tv',
    TALLYLAMP_TV_PASSWORD: 'tv',
  };
  const env: Record<string, string> = {
    PATH: process.env.PATH ?? '',
    HOME: dir,
    // The server picks the port and says which: one picked here and bound a moment later can be taken in between.
    TALLYLAMP_LISTEN: '127.0.0.1:0',
    TALLYLAMP_DATA: path.join(dir, 'data'),
    TALLYLAMP_MEDIA: path.join(dir, 'media'),
    ...(bare ? {} : household),
    // Stand-ins for the two online services; both stay off until a spec enters a key.
    TALLYLAMP_OPENSUBTITLES_URL: `${panelUrl}/_fake/opensubtitles/api/v1`,
    TALLYLAMP_TRAKT_URL: `${panelUrl}/_fake/trakt`,
    TZ: Intl.DateTimeFormat().resolvedOptions().timeZone,
    // The films are invented: how long they run is stated, in the place of the table of real ones.
    TALLYLAMP_LENGTHS: 'The Tin Meridian=2;Small Hours in Vell=2',
    ...extra,
  };
  const child = image ? spawnImage(image, env) : spawn(serverBin, [], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  const w = watch(child);
  const stop = async () => {
    await w.stop();
    await rm(dir, { recursive: true, force: true });
  };
  let url = '';
  try {
    await until('the server to answer', 30_000, async () => {
      if (child.exitCode !== null) throw new Error(`server exited:\n${w.log()}`);
      const at = /msg="Tallylamp is listening" address=(\S+)/.exec(w.log())?.[1];
      if (!at) return undefined;
      url = `http://${at}`;
      try {
        const res = await fetch(`${url}/api/health`, { signal: AbortSignal.timeout(2_000) });
        return res.ok ? true : undefined;
      } catch {
        return undefined; // not listening yet
      }
    });
    return { url, log: w.log, stop };
  } catch (e) {
    await stop();
    throw e;
  }
}
