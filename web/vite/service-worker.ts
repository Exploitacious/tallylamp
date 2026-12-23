import { createHash } from 'node:crypto';
import type { Plugin } from 'vite';

/**
 * Builds src/sw.ts into /sw.js and tells it what to keep: every hashed file of the first screens, the page and the icons. The big
 * player library is left out; it is kept the first time something plays.
 */
export function serviceWorker(): Plugin {
  let id: string | undefined;
  return {
    name: 'tallylamp-sw',
    apply: 'build',
    buildStart() {
      id = this.emitFile({ type: 'chunk', id: 'src/sw.ts', fileName: 'sw.js' });
    },
    generateBundle(_o, bundle) {
      if (!id) return;
      const files = Object.keys(bundle).filter(
        (f) => /\.(?:js|css|woff2)$/.test(f) && f !== 'sw.js' && !/^assets\/hls-/.test(f),
      );
      const list = [
        './',
        'boot.js',
        'manifest.webmanifest',
        'icons/favicon.svg',
        'icons/icon-192.png',
        ...files.sort(),
      ];
      const version = createHash('sha256').update(list.join('\n')).digest('hex').slice(0, 12);
      const sw = bundle['sw.js'];
      if (sw?.type !== 'chunk') throw new Error('sw.js was not built');
      sw.code = `const VERSION=${JSON.stringify(version)},FILES=${JSON.stringify(list)};${sw.code}`;
    },
  };
}
