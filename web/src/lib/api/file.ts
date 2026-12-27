/**
 * A file the house keeps as plain text (a screen's log, a film's subtitles). It is not JSON, so it does not go through
 * `call`, and it needs its own deadline: every request has one. Kept apart so that it is not in the first script.
 */
export async function textFile(url: string, deadline = 15_000): Promise<string> {
  const stop = new AbortController(); // not AbortSignal.timeout: the older TV browsers do not have it
  const timer = setTimeout(() => stop.abort(), deadline);
  try {
    const res = await fetch(url, { credentials: 'same-origin', signal: stop.signal });
    if (!res.ok) throw new Error(`${url}: ${res.status}`);
    return await res.text();
  } finally {
    clearTimeout(timer);
  }
}
