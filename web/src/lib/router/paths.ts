/** Typed paths: `/guide/:scope?` and friends. A trailing `*` takes the rest, slashes included. */

type Segment<S extends string> = S extends `:${infer N}?`
  ? { [K in N]?: string }
  : S extends `:${infer N}*`
    ? { [K in N]: string }
    : S extends `:${infer N}`
      ? { [K in N]: string }
      : unknown;

export type Params<P extends string> = P extends `${infer H}/${infer T}` ? Segment<H> & Params<T> : Segment<P>;

export type Query = Record<string, string | number | boolean | undefined | null>;

export interface Compiled {
  match(path: string): Record<string, string> | null;
  build(params: Record<string, string | undefined>): string;
}

/** Keys such as `c:us:cnn` stay readable in the address bar. */
const encode = (s: string) => encodeURIComponent(s).replace(/%3A/gi, ':');

function decode(s: string): string {
  try {
    return decodeURIComponent(s);
  } catch {
    return s; // a stray % typed by hand
  }
}

export function compile(pattern: string): Compiled {
  const parts = pattern.split('/').filter(Boolean);
  return {
    match(path) {
      const have = path.split('/').filter(Boolean);
      const out: Record<string, string> = {};
      let i = 0;
      for (const part of parts) {
        if (!part.startsWith(':')) {
          if (have[i++] !== part) return null;
        } else if (part.endsWith('*')) {
          if (i >= have.length) return null;
          out[part.slice(1, -1)] = have.slice(i).map(decode).join('/');
          return out;
        } else {
          const name = part.replace(/^:|\?$/g, '');
          const value = have[i++];
          if (value !== undefined) out[name] = decode(value);
          else if (!part.endsWith('?')) return null;
        }
      }
      return i < have.length ? null : out;
    },
    build(params) {
      const bits: string[] = [];
      for (const part of parts) {
        if (!part.startsWith(':')) {
          bits.push(part);
          continue;
        }
        const value = params[part.replace(/^:|[?*]$/g, '')];
        if (value === undefined || value === '') continue;
        bits.push(part.endsWith('*') ? value.split('/').map(encode).join('/') : encode(value));
      }
      return bits.join('/');
    },
  };
}

export function queryString(query: Query | undefined): string {
  if (!query) return '';
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== '' && v !== false) q.set(k, v === true ? '1' : String(v));
  }
  const s = q.toString();
  return s ? `?${s.replace(/%3A/gi, ':')}` : '';
}
