/**
 * Loads the version of the app the server has now. With a service worker the old shell would only come back from the cache, so
 * the new worker has to take over first; the page reloads when it has (see main.ts). Whatever happens, it reloads.
 */
export async function loadLatest(): Promise<void> {
  const late = setTimeout(() => location.reload(), 6000);
  try {
    const reg = await navigator.serviceWorker?.getRegistration();
    if (reg && navigator.serviceWorker.controller) {
      if (!reg.waiting) await reg.update();
      const next = reg.waiting ?? reg.installing;
      if (next) {
        const over = () => next.state === 'installed' && next.postMessage({ do: 'take-over' });
        next.addEventListener('statechange', over);
        over();
        return;
      }
    }
  } catch (err) {
    console.info('the new version is loaded without the service worker', err);
  }
  clearTimeout(late);
  location.reload();
}
