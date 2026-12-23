import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

export default {
  // Styles are plain CSS; Vite lowers them for older browsers after Svelte has scoped them.
  preprocess: vitePreprocess({ script: true, style: false }),
  compilerOptions: { runes: true },
};
