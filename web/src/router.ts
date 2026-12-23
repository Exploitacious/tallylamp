import { Router } from './lib/router/router.svelte';
import { routes } from './routes';

export const router = new Router(routes, document.baseURI);
