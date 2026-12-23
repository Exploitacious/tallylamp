import type { IncomingMessage, ServerResponse } from 'node:http';
import { readFileSync } from 'node:fs';
import type { Plugin } from 'vite';
import { answer, apply } from './routes.ts';
import { DEFAULTS, room } from './state.ts';

/**
 * The pretend server, inside Vite: `npm run mock`, or `npm run preview` for the built app.
 *
 * - `?mock=line:tv,tune:400` on any page sets things up and stays set. The settings are in state.ts.
 * - `?room=anything` gives this browser a house of its own (kept in a cookie), so tests do not share favorites.
 * - `/__mock` is a small control panel: put someone on the line, ask a question, break the provider.
 */
type Next = () => void;

const roomOf = (req: IncomingMessage) => /(?:^|;\s*)room=([\w-]+)/.exec(req.headers.cookie ?? '')?.[1] ?? 'main';

function middleware() {
  return (req: IncomingMessage & { originalUrl?: string }, res: ServerResponse, next: Next): void => {
    const url = new URL(req.originalUrl ?? req.url ?? '/', 'http://mock');
    let name = roomOf(req);
    if (url.pathname === '/__mock') {
      if (req.method === 'POST') {
        const r = room(name);
        const does = url.searchParams.get('do');
        if (does === 'prompt') r.prompt(url.searchParams.get('kind') ?? 'ask');
        else if (does === 'notice')
          r.send('notice', {
            say: 'Quiz Night starts in 5 minutes on Beacon.',
            kind: 'good',
            action: { id: 'watch', label: 'Watch', target: { key: r.favorites[2] ?? 'c:us:beacon' } },
          });
        else if (does === 'stopped' && r.playing) {
          r.send('stopped', {
            session: r.playing.session.id,
            title:
              url.searchParams.get('kind') === 'tv'
                ? 'Living room TV switched to Fieldhouse. Your place is saved.'
                : 'Mila switched to Crest. Your place is saved.',
            saved: true,
            resume: r.playing.session.card,
          });
          r.stop();
          r.settings.line = url.searchParams.get('kind') === 'tv' ? 'tv' : 'kitchen';
          r.applyLine();
          r.tellLine();
        } else if (does === 'command') {
          r.send('command', { do: url.searchParams.get('kind') ?? 'toggle', from: 'Kitchen iPad' });
        } else if (does === 'reset') {
          r.settings = { ...DEFAULTS };
          r.reset();
          r.tellLine();
        } else if (does === 'drop') for (const s of r.streams) s.destroy();
        else apply(r, url.searchParams.get('set') ?? '');
        res.writeHead(204).end();
        return;
      }
      res
        .writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
        .end(
          readFileSync(new URL('./panel.html', import.meta.url), 'utf8').replace(
            "'__SETTINGS__'",
            JSON.stringify(room(name).settings),
          ),
        );
      return;
    }
    const page = req.method === 'GET' && (req.headers.accept ?? '').includes('text/html');
    if (page) {
      const wanted = url.searchParams.get('room');
      if (wanted && /^[\w-]+$/.test(wanted)) {
        name = wanted;
        res.setHeader('Set-Cookie', `room=${wanted}; Path=/; SameSite=Lax`);
      }
      const set = url.searchParams.get('mock');
      if (set) apply(room(name), set);
    }
    void answer(req, res, url, name).then((done) => {
      if (!done) next();
    });
  };
}

export function mock(): Plugin {
  return {
    name: 'tallylamp-mock',
    configureServer(server) {
      server.middlewares.use(middleware());
    },
    configurePreviewServer(server) {
      server.middlewares.use(middleware());
    },
  };
}
