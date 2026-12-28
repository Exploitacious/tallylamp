/**
 * The last answers, kept on this screen so the app opens to something at once.
 *
 * Two shelves: `now` (localStorage) is read before the first paint and holds only the small answers the first screen needs;
 * `later` (IndexedDB) holds the rest. Every value carries the build that wrote it, so a new version never reads an old
 * shape, and belongs to one profile, so nobody sees another person's history. Losing any of it costs a refresh, so a full or
 * blocked store is reported once and otherwise ignored.
 */
interface Envelope<T> {
  b: string;
  at: number;
  v: T;
}
export interface Kept<T> {
  at: number;
  value: T;
}

const PREFIX = 'tl:';
const NOW_LIMIT = 400_000;
const LATER_LIMIT = 400;

let warned = false;
function problem(what: string, err: unknown): void {
  if (warned) return;
  warned = true;
  console.warn(`${what}; the app still works, it only opens slower`, err);
}

let profile = '';
export function persistFor(profileId: string | undefined): void {
  profile = profileId ?? '';
}
const name = (key: string) => `${PREFIX}${profile}:${key}`;

export function readNow<T>(key: string): Kept<T> | undefined {
  try {
    const raw = localStorage.getItem(name(key));
    if (!raw) return undefined;
    const e = JSON.parse(raw) as Envelope<T>;
    return e.b === __BUILD__ ? { at: e.at, value: e.v } : undefined;
  } catch (err) {
    problem('kept answers could not be read', err);
    return undefined;
  }
}

export function writeNow<T>(key: string, value: T): void {
  try {
    const raw = JSON.stringify({ b: __BUILD__, at: Date.now(), v: value } satisfies Envelope<T>);
    if (raw.length < NOW_LIMIT) localStorage.setItem(name(key), raw);
    else localStorage.removeItem(name(key));
  } catch (err) {
    problem('an answer could not be kept', err);
  }
}

let opening: Promise<IDBDatabase> | undefined;
function database(): Promise<IDBDatabase> {
  opening ??= new Promise((resolve, reject) => {
    const req = indexedDB.open('tallylamp', 1);
    req.onupgradeneeded = () => {
      const store = req.result.createObjectStore('answers');
      store.createIndex('at', 'at');
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('IndexedDB did not open'));
    req.onblocked = () => reject(new Error('IndexedDB is blocked by another tab'));
  });
  return opening;
}
function done<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('IndexedDB request failed'));
  });
}

export async function readLater<T>(key: string): Promise<Kept<T> | undefined> {
  const k = name(key);
  try {
    const db = await database();
    const e = (await done(db.transaction('answers').objectStore('answers').get(k))) as Envelope<T> | undefined;
    return e && e.b === __BUILD__ ? { at: e.at, value: e.v } : undefined;
  } catch (err) {
    problem('kept answers could not be read', err);
    return undefined;
  }
}

let writes = 0;
export async function writeLater<T>(key: string, value: T): Promise<void> {
  const k = name(key);
  try {
    const db = await database();
    const store = db.transaction('answers', 'readwrite').objectStore('answers');
    await done(store.put({ b: __BUILD__, at: Date.now(), v: value } satisfies Envelope<T>, k));
    if (++writes % 40 === 0) await trim(db);
  } catch (err) {
    problem('an answer could not be kept', err);
  }
}

async function trim(db: IDBDatabase): Promise<void> {
  const store = db.transaction('answers', 'readwrite').objectStore('answers');
  let over = (await done(store.count())) - LATER_LIMIT;
  if (over <= 0) return;
  const cursor = store.index('at').openCursor();
  cursor.onsuccess = () => {
    const c = cursor.result;
    if (!c || over-- <= 0) return;
    c.delete();
    c.continue();
  };
}

/** What names titles beside the answers: their picture's shape, chosen voices and subtitles, what was on, where the pages were. */
const TITLES = /^tl(?::|-(?:shapes|tracks|left)$)/;

// A browser whose storage does not answer must not hold somebody on a page they have left: the next one clears again.
const PATIENCE = 2000;
/** Signed out, here or from another screen, or handed to a child: nothing of anybody stays behind. How the app looks and sounds here does. */
export async function forgetAll(): Promise<void> {
  try {
    for (const store of [localStorage, sessionStorage])
      for (const k of Object.keys(store)) if (TITLES.test(k)) store.removeItem(k);
    await Promise.race([
      Promise.all([
        'caches' in globalThis && caches.delete('images'), // sw.ts keeps them; not over plain http
        drop((answers) => answers.clear()),
      ]),
      new Promise((_, no) => setTimeout(no, PATIENCE, 'no answer')),
    ]);
  } catch (err) {
    problem('kept answers could not be cleared', err);
  }
}

/** Another grown-up took the screen, or nobody yet: the answers of everybody but `stays` go. Their last searches wait for them. */
export async function forgetOthers(stays = ''): Promise<void> {
  try {
    for (const k of Object.keys(localStorage)) {
      const [app, who] = k.split(':');
      if (app === 'tl' && who && who !== stays && who !== 'recent') localStorage.removeItem(k);
    }
    const mine = `${PREFIX}${stays}:`;
    await drop((answers) => answers.delete(IDBKeyRange.upperBound(mine, true)));
    await drop((answers) => answers.delete(IDBKeyRange.lowerBound(`${mine}\uffff`)));
  } catch (err) {
    problem('kept answers could not be cleared', err);
  }
}
async function drop(what: (answers: IDBObjectStore) => IDBRequest<undefined>): Promise<void> {
  await done(what((await database()).transaction('answers', 'readwrite').objectStore('answers')));
}
