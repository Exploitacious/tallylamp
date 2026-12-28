/**
 * A window of its own shape on the same sign-in, and what is cut in it. Words are measured on the page itself: one that is
 * ended by an ellipsis or squeezed to a sliver is not there.
 */
import type { Browser, Locator, Page } from '@playwright/test';
import type { App } from './app.ts';
import { listen } from './test.ts';

export interface Shape {
  width: number;
  height: number;
  /** The browser's own text size in px: 16 as it comes, 32 at 200%. */
  text?: number;
  touch?: boolean;
}

/** The same sign-in in a window of its own shape. */
export async function shaped(browser: Browser, app: App, shape: Shape, mistakes: string[]): Promise<Page> {
  const context = await browser.newContext({
    viewport: { width: shape.width, height: shape.height },
    storageState: await app.page.context().storageState(),
    serviceWorkers: 'block',
    ...(shape.touch ? { hasTouch: true, isMobile: true } : {}),
  });
  const page = await context.newPage();
  listen(page, mistakes);
  if (shape.text) {
    const chrome = await context.newCDPSession(page);
    await chrome.send('Page.enable');
    await chrome.send('Page.setFontSizes', { fontSizes: { standard: shape.text, fixed: 13 } });
  }
  return page;
}

/** Those of which not every word is shown, or which have less than `least` px for them. */
export const cut = (all: Locator, least = 0) =>
  all.evaluateAll(
    (els, least) =>
      els
        .filter(
          (el) =>
            el.clientWidth < Math.max(1, least) ||
            el.scrollWidth > el.clientWidth + 1 ||
            el.scrollHeight > el.clientHeight + 2,
        )
        .map((el) => `${el.clientWidth}px: ${el.textContent!.trim()}`),
    least,
  );
