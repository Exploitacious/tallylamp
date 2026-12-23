import type { Plugin } from 'vite';

const THEIRS = "el.src = 'data:,WEBVTT';";
const OURS = "el.src = (globalThis.__emptyTrack ??= URL.createObjectURL(new Blob(['WEBVTT'], { type: 'text/vtt' })));";

/**
 * hls.js gives every subtitle track it makes an empty file from a data: address, which the page's policy refuses
 * (media-src 'self' blob:). It gets the same file from a blob: address, so the policy need not be widened for it.
 */
export function emptyTrack(): Plugin {
  let found = false;
  return {
    name: 'tallylamp-empty-track',
    apply: 'build',
    transform(code, id) {
      if (!/\/hls\.js\/dist\/hls[^/]*\.mjs$/.test(id)) return;
      if (code.split(THEIRS).length !== 2)
        this.error('hls.js makes its tracks in another way now: look at this plugin again');
      found = true;
      return { code: code.replace(THEIRS, OURS), map: null };
    },
    buildEnd(error) {
      if (!error && !found) this.error('hls.js is not where it was: look at this plugin again');
    },
  };
}
