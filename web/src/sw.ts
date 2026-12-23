/**
 * The service worker: the shell opens without the network, and artwork is kept up to a limit. Answers are not its business: the app
 * keeps the last ones itself (lib/api/persist.ts) and says that they are old, which it could not when they came from here. A new
 * version waits until the person says so.
 */
export {};
declare const self: ServiceWorkerGlobalScope;

/** Written in front of this file by vite/service-worker.ts. */
declare const VERSION: string;
declare const FILES: string[];
const SHELL = `shell-${VERSION}`;
const IMAGES = 'images';
const MAX_IMAGES = 900;
/** A `Vary` header is about other people's caches: a hashed file is the same file whoever asks. */
const ANY = { ignoreVary: true } as const;

const base = new URL('./', self.location.href);
const inside = (url: URL) =>
  url.origin === base.origin && url.pathname.startsWith(base.pathname)
    ? url.pathname.slice(base.pathname.length)
    : undefined;

/**
 * Where the browser has them, static routes: the page and its files come straight from the cache and answers and media straight from the
 * network, without waking this worker. On a television waking it takes longer than the answer.
 */
interface RouterSource {
  condition: { urlPattern: string };
  source: { cacheName: string } | 'network';
}
type Install = ExtendableEvent & { addRoutes?: (r: RouterSource[]) => Promise<void> };

self.addEventListener('install', (event) => {
  const e = event as Install;
  e.waitUntil(
    (async () => {
      const from = (path: string, source: RouterSource['source'] = { cacheName: SHELL }): RouterSource => ({
        condition: { urlPattern: base.pathname + path },
        source,
      });
      try {
        await e.addRoutes?.([
          from(''),
          from('assets/*'),
          from('boot.js'),
          from('api/*', 'network'),
          from('m/*', 'network'),
        ]);
      } catch (err) {
        console.info('static routes were refused; the worker answers instead', err);
      }
      const cache = await caches.open(SHELL);
      // Hashed files that the last version already has are copied, not fetched.
      await Promise.all(
        FILES.map(async (f) => {
          const url = new URL(f, base).href;
          const had = f.startsWith('assets/') ? await caches.match(url, ANY) : undefined;
          if (had) await cache.put(url, had);
          else {
            const res = await fetch(new Request(url, { cache: 'reload' }));
            if (!res.ok) throw new Error(`${f} answered ${res.status}`);
            await cache.put(url, plain(res));
          }
        }),
      );
    })(),
  );
});

/**
 * Static routes cannot be told to ignore `Vary`, and would miss for anything a page asks differently than this worker. Compression is not
 * such a thing. The original is kept where it can be: the browser stores the compiled script beside it, and not beside a copy.
 */
function plain(res: Response): Response {
  if (/^(?:accept-encoding)?$/i.test(res.headers.get('Vary') ?? '')) return res;
  const headers = new Headers(res.headers);
  headers.delete('Vary');
  return new Response(res.body, { status: res.status, headers });
}

self.addEventListener('activate', (e) => {
  e.waitUntil(
    (async () => {
      for (const name of await caches.keys()) if (name !== SHELL && name !== IMAGES) await caches.delete(name);
      await self.clients.claim();
    })(),
  );
});

self.addEventListener('message', (e) => {
  const what = (e.data as { do?: string } | null)?.do;
  if (what === 'take-over') void self.skipWaiting();
});

self.addEventListener('fetch', (e) => {
  const { request } = e;
  if (request.method !== 'GET') return;
  const path = inside(new URL(request.url));
  if (path === undefined || path.startsWith('m/') || path.startsWith('api/')) return;
  if (request.mode === 'navigate') return e.respondWith(page());
  if (path.startsWith('img/')) return e.respondWith(picture(e));
  if (path.startsWith('assets/')) return e.respondWith(asset(request));
  if (FILES.includes(path)) e.respondWith(caches.match(request, ANY).then((hit) => hit ?? fetch(request)));
});

/** Every address is the same page. From the cache: the version on screen is the version that was installed. */
async function page(): Promise<Response> {
  const hit = await (await caches.open(SHELL)).match(base.href, ANY);
  return hit ?? fetch(base.href);
}

async function asset(request: Request): Promise<Response> {
  const hit = await caches.match(request, ANY);
  if (hit) return hit;
  const res = await fetch(request);
  if (res.ok) await (await caches.open(SHELL)).put(request, res.clone());
  return res;
}

/** What the house says while Tallylamp is closed here. The browser has unlocked it already (internal/push). */
self.addEventListener('push', (e) => {
  let n: { title?: string; body?: string; path?: string; tag?: string } = {};
  try {
    n = (e.data?.json() ?? {}) as typeof n;
  } catch {
    // Something else than what this house sends. A push has to show something.
  }
  e.waitUntil(
    self.registration.showNotification(n.title || 'Tallylamp', {
      ...(n.body ? { body: n.body } : {}),
      ...(n.tag ? { tag: n.tag } : {}),
      icon: new URL('icons/icon-192.png', base).href,
      data: { path: n.path ?? '' },
    }),
  );
});

self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  const path = (e.notification.data as { path?: string } | null)?.path ?? '';
  const to = new URL(path.replace(/^\/+/, ''), base);
  e.waitUntil(
    (async () => {
      if (inside(to) === undefined) return; // never out of the app
      const open = await self.clients.matchAll({ type: 'window' });
      const here = open.find((c) => inside(new URL(c.url)) !== undefined);
      if (!here) return void (await self.clients.openWindow(to));
      await here.focus();
      await here.navigate(to);
    })(),
  );
});

let added = 0;
async function picture(e: FetchEvent): Promise<Response> {
  const cache = await caches.open(IMAGES);
  const hit = await cache.match(e.request, ANY);
  if (hit) return hit;
  const res = await fetch(e.request);
  // 204: there is no such picture for now
  if (res.status === 200) {
    const copy = res.clone();
    e.waitUntil(
      (async () => {
        await cache.put(e.request, copy);
        if (++added % 50) return;
        const keys = await cache.keys(); // oldest first
        await Promise.all(keys.slice(0, Math.max(0, keys.length - MAX_IMAGES)).map((k) => cache.delete(k)));
      })(),
    );
  }
  return res;
}
