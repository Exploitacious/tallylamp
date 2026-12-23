import { svelte } from '@sveltejs/vite-plugin-svelte';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';
import { mock } from './mock/plugin.ts';
import { emptyTrack } from './vite/empty-track.ts';
import { firstFile } from './vite/first-file.ts';
import { serviceWorker } from './vite/service-worker.ts';

/** What this build is, for answers kept on a screen. */
function build(): string {
  try {
    return execFileSync('git', ['rev-parse', '--short', 'HEAD'], { encoding: 'utf8' }).trim();
  } catch {
    return 'dev'; // built from a tarball
  }
}

export default defineConfig(({ mode, command }) => ({
  // Relative, so the server can put the app under any path by rewriting <base href>.
  base: command === 'build' ? './' : '/',
  define: { __BUILD__: JSON.stringify(command === 'build' ? `${build()}-${Date.now().toString(36)}` : 'dev') },
  resolve: {
    // Tests run the browser's half of Svelte, not the server's.
    ...(process.env.VITEST ? { conditions: ['browser'] } : {}),
    alias: {
      $lib: fileURLToPath(new URL('./src/lib', import.meta.url)),
      $ui: fileURLToPath(new URL('./src/lib/ui/index.ts', import.meta.url)),
    },
  },
  plugins: [svelte(), emptyTrack(), serviceWorker(), firstFile(), mode === 'mock' && mock()],
  css: { transformer: 'lightningcss' as const },
  build: {
    outDir: 'dist',
    // Televisions from about 2023 on (Chrome 94), Safari 15.4 and Firefox 115. They all run ES2022 as written; naming them here
    // makes the bundler rewrite private fields into slower and larger helpers.
    target: 'es2022',
    cssTarget: ['chrome94', 'safari15.4', 'firefox115'],
    modulePreload: { polyfill: false },
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 700,
    rolldownOptions: {
      // Svelte's class for custom elements runs code where it is defined, so it stays although nothing here makes any.
      treeshake: { moduleSideEffects: [{ test: /svelte\/.*\/custom-element\.js$/, sideEffects: false }] },
    },
  },
  server: {
    port: 5173,
    ...(mode === 'mock'
      ? {}
      : {
          proxy: Object.fromEntries(
            ['/api', '/m/', '/img'].map((p) => [
              p,
              { target: process.env.TALLYLAMP ?? 'http://127.0.0.1:9292', changeOrigin: false },
            ]),
          ),
        }),
  },
  test: { environment: 'happy-dom', include: ['src/**/*.test.ts'] },
}));
