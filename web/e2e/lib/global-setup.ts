import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { bin, hasServer, mediaCache, panelBin, root, serverBin } from './paths.ts';

const go = process.env.GO ?? 'go';

function run(cmd: string, args: string[], cwd = root) {
  execFileSync(cmd, args, { cwd, stdio: 'inherit', env: { ...process.env, CGO_ENABLED: '0' } });
}

/** Build the panel, the web app and the server, and make the film files once. */
export default function globalSetup() {
  mkdirSync(bin, { recursive: true });
  run(go, ['build', '-o', panelBin, './cmd/fakepanel']);

  if (hasServer) {
    const web = path.join(root, 'web');
    if (existsSync(path.join(web, 'package.json'))) {
      const pkg = JSON.parse(readFileSync(path.join(web, 'package.json'), 'utf8')) as {
        scripts?: Record<string, string>;
      };
      if (pkg.scripts?.build) {
        if (!existsSync(path.join(web, 'node_modules'))) run('npm', ['ci', '--no-audit', '--no-fund'], web);
        run('npm', ['run', 'build'], web);
        writeFileSync(path.join(web, 'dist', '.keep'), ''); // the build empties dist
      }
    }
    run(go, ['build', '-o', serverBin, './cmd/tallylamp']);
  }

  run(panelBin, ['-fast', '-make-media', '-cache', mediaCache]);
}
