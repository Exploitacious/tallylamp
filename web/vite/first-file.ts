import type { Plugin } from 'vite';

/**
 * How the app's own files are loaded.
 *
 * Compiled ahead: the first line of a file asks the browser to compile every function while the file arrives, on another thread. The
 * compiled form is then kept beside the cached file, so later visits do not compile at all. Without the line the page's own thread
 * compiles each function at its first call, which was half the work of opening Home (v8.dev/blog/explicit-compile-hints). A browser that
 * does not know it reads a comment. Not for the player library, most of which is never called, nor for the service worker.
 *
 * Drawn once: the page waits with its first drawing for the script, which is about to fill it. An empty page before that costs a weak
 * screen a tenth of the whole.
 */
const LINE = '//# allFunctionsCalledOnLoad\n';

export function firstFile(): Plugin {
  return {
    name: 'tallylamp-first-file',
    apply: 'build',
    generateBundle: {
      order: 'post', // it has to be the first line, before what others put in front
      handler(_o, bundle) {
        for (const c of Object.values(bundle))
          if (c.type === 'chunk' && c.name !== 'hls' && c.name !== 'sw') c.code = LINE + c.code;
      },
    },
    transformIndexHtml: {
      order: 'post',
      handler: (html) => {
        const out = html.replace('<script type="module"', '<script type="module" blocking="render"');
        if (out === html) throw new Error('index.html has no module script');
        return out;
      },
    },
  };
}
