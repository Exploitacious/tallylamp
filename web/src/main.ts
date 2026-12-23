import { mount } from 'svelte';
import './styles/tokens.css';
import './styles/base.css';
import App from './App.svelte';
import { notices } from './lib/api';
import { loadLatest } from './lib/update';
import { bring } from './routes';
import Home from './routes/Home.svelte';

bring(Home);
mount(App, { target: document.getElementById('app')! });

/** The service worker keeps the shell and the last answers. Updates are offered, never forced on someone who is watching. */
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  addEventListener('load', async () => {
    try {
      const reg = await navigator.serviceWorker.register(new URL('sw.js', document.baseURI), {
        type: 'module',
        scope: new URL('.', document.baseURI).pathname,
      });
      const offer = (worker: ServiceWorker | null) => {
        if (!worker || !navigator.serviceWorker.controller) return;
        notices.say('A new version of Tallylamp is ready.', {
          stay: 0,
          action: { label: 'Load it', run: () => void loadLatest() },
        });
      };
      if (reg.waiting) offer(reg.waiting);
      reg.addEventListener('updatefound', () => {
        const w = reg.installing;
        w?.addEventListener('statechange', () => w.state === 'installed' && offer(w));
      });
      let reloading = false;
      const had = !!navigator.serviceWorker.controller;
      navigator.serviceWorker.addEventListener('controllerchange', () => {
        if (!had || reloading) return;
        reloading = true;
        location.reload();
      });
      setInterval(() => void reg.update().catch(() => undefined), 60 * 60 * 1000); // offline: next hour will do
    } catch (err) {
      console.info('the app will not open offline', err); // plain http on the house network
    }
  });
}
