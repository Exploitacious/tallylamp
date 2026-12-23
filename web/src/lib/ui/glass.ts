/**
 * Which glass a logo stands on: light for a dark one, dark for a light one. The server says so once it has looked at the picture;
 * the first screen that shows a logo is ahead of it and looks for itself, or a dark logo would sit unseen on dark glass.
 */
export type Glass = 'light' | 'dark';

const known = new Map<string, Glass>();
/** As in the server (`internal/browse`): below this a picture counts as dark. */
const DARK = 0.42;
const W = 24;
const H = 15;
let canvas: CanvasRenderingContext2D | null | undefined;

/** What the server said, else what was found here, else dark: most logos are light. */
export function glassOf(logo: string | undefined, said: string | undefined): Glass {
  if (said === 'light' || said === 'dark') return said;
  return (logo ? known.get(logo) : undefined) ?? 'dark';
}

/** Looks at a loaded logo, once. */
export function lookAt(logo: string, img: HTMLImageElement): Glass {
  const had = known.get(logo);
  if (had) return had;
  canvas ??= Object.assign(document.createElement('canvas'), { width: W, height: H }).getContext('2d', {
    willReadFrequently: true,
  });
  if (!canvas) return 'dark';
  canvas.clearRect(0, 0, W, H);
  canvas.drawImage(img, 0, 0, W, H);
  const glass = glassFor(canvas.getImageData(0, 0, W, H).data);
  if (known.size > 2000) known.clear();
  known.set(logo, glass);
  return glass;
}

/** The glass for some pixels, four numbers each. Only what can be seen counts. */
export function glassFor(px: ArrayLike<number>): Glass {
  let light = 0;
  let seen = 0;
  let black = 0;
  let white = 0;
  for (let i = 0; i < px.length; i += 4) {
    const a = px[i + 3]! / 255;
    const l = (0.2126 * px[i]! + 0.7152 * px[i + 1]! + 0.0722 * px[i + 2]!) / 255;
    light += a * l;
    seen += a;
    if (l < 0.18) black += a;
    else if (l > 0.85) white += a;
  }
  // A bright picture with its name in black letters is read by the letters.
  return seen > 0 && (light / seen < DARK || (black / seen > 0.12 && black > white)) ? 'light' : 'dark';
}
