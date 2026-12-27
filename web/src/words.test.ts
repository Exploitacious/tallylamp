// @vitest-environment node
/*
 * The words the app no longer uses (docs/DESIGN.md "Words") must not come back where a person reads them. Read here is every text
 * of every component and module: what stands between tags, what an attribute says, and every literal that looks like a sentence.
 * What nobody reads is left out: comments, log messages, errors for developers, styles, and the words Settings is searched by.
 */
import { parse } from 'svelte/compiler';
import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const sources = import.meta.glob<string>(['./**/*.{svelte,ts}', '!./**/*.test.ts', '!./**/*.d.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
});
/** The kit is a page for building the app, only in development: nobody's page. */
const NOBODYS = [/^\.\/kit\//];

const OUT: [RegExp, string][] = [
  [/\bthe line\b/i, 'provider connection, or stream'],
  [
    /\b(?:the|a|this|your) house\b|\bin the house\b|\bhouse (?:password|log)\b/i,
    'household, your server, or Saved on server',
  ],
  [/\breel\b|\bwinding\b/i, 'live TV buffer, rewind'],
  [/\b(?:this|that|a new|new|other|another|every|each|any) screens?\b|\bscreens in\b/i, 'device'],
  [/\bthe box\b/i, 'this TV, this device'],
  [/\b(?:grown-?ups?|kids|a kid|somebody)\b/i, 'adult, child, someone'],
  [/\bin sight\b/i, 'shown'],
  [/\bas it was\b|\bout of the box\b|\btak(?:e|en) back\b/i, 'Reset to default, Undo'],
  [/\bcopies\b|\b(?:this|another|other) copy\b/i, 'versions, or feeds'],
  [/\bfacts\b|\b\d* ?pictures\b/i, 'playback statistics, frames'],
  [/\bsound\b/i, 'audio'],
  [/\bEvening\b|\bDaylight\b|\bGlass:|^Look$|\bLook and\b/, 'Dark, Light, Appearance'],
  [/\bAnd then\b|\bit goes away\b/i, 'When the program starts'],
  [/\bbegin early\b|\brun over\b|\bgo on after\b|\bnot a minute\b/i, 'Start early, End late, None'],
  [/\bgives? way\b|\bcomes? first\b|\bwhoever is watching\b/i, 'name what stops'],
  [/\ba time of my own\b|\brecord a show\b/i, 'Schedule a recording, Record a series'],
  [/\bmy list\b/i, 'Watchlist, channel lists'],
  [/^[A-Z].*\bheld\b|\bpressed\b|\bevery key\b|^Keys$/i, 'long press, keyboard shortcuts'],
  [/\bread (?:again|the lists)\b|\bthe lists\b/i, 'Refresh'],
  [/\bgo(?:es)? on\b/i, 'Resume or Continue'],
  [
    /\bcome in\b|\blet (?:it|this \w+) in\b|\bcoming in\b|\bbring(?:ing)? (?:it )?in(?:to)?\b/i,
    'Sign in, Pair, Save to server',
  ],
  [/\blabelled\b|\bgrey\b|\bany more\b|\d %|\buser name\b/i, 'US spelling'],
  [/\btimeout\b|\boffset\b|\bgain\b|\bdebugger\b|\btransition\b/i, 'plain words'],
  [/\bcinema\b/i, 'movie theater'],
  // A number, or what stands in its place in a template, and a short unit after it.
  [/[0-9\u2026] (?:s|sec|secs|min|mins|h|hr|hrs)\b/, 'seconds, minutes, hours'],
  [/\bstart recording early\b|\bstop recording late\b/i, 'Start early, End late'],
  [/\bmatch device\b/i, 'Use device theme'],
  [/\bsign out this\b/i, 'Sign out of this device'],
  [/\bTV app's (?:username|password)$/i, 'TV app username, TV app password'],
  // The headings of one choice; a sentence may still speak of languages and countries.
  [
    /^(?:languages and countries|channel countries|languages you watch)$/i,
    'Languages and regions, Default languages, Channel regions',
  ],
];

/** Whether a literal is a text somebody could read, and not an id, a path, a class or a style. */
const reads = (s: string) =>
  /[A-Za-z]{2}/.test(s) &&
  !/^[a-z0-9_.\-/:#%?=&{}$[\]"'()]+$/.test(s) &&
  !/(?:^|, )\.[a-z]/.test(s) &&
  (/\s/.test(s.trim()) || /^[A-Z][a-z]/.test(s));

function literals(code: string, out: string[]): void {
  const file = ts.createSourceFile('x.ts', code, ts.ScriptTarget.Latest, true);
  const visit = (n: ts.Node): void => {
    if (ts.isImportDeclaration(n) || ts.isExportDeclaration(n) || ts.isTypeNode(n)) return;
    // For whoever reads a log, never for whoever watches.
    if (ts.isCallExpression(n) && /^console\./.test(n.expression.getText())) return;
    if (ts.isNewExpression(n) && /Error$/.test(n.expression.getText()) && n.expression.getText() !== 'ApiError') return;
    // What a command or a setting is searched by: the old words stay there, so that who knows them still finds it.
    if (ts.isPropertyAssignment(n) && n.name.getText() === 'words') return;
    if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) {
      if (reads(n.text)) out.push(n.text);
    } else if (ts.isTemplateExpression(n)) {
      const whole = n.head.text + n.templateSpans.map((s) => `\u2026${s.literal.text}`).join('');
      if (reads(whole)) out.push(whole);
      n.templateSpans.forEach((s) => visit(s.expression));
      return;
    }
    ts.forEachChild(n, visit);
  };
  visit(file);
}

/** Attributes that are never read by anybody. */
const UNREAD =
  /^(?:class|id|style|href|src|type|role|data-|d$|viewBox|fill|stroke|for$|autocomplete|inputmode|enterkeyhint|accept|rel|target|icon$)/;

type Node = { type?: string; [k: string]: unknown };
function markup(node: unknown, code: string, out: string[]): void {
  if (Array.isArray(node)) return node.forEach((n) => markup(n, code, out));
  if (!node || typeof node !== 'object') return;
  const n = node as Node;
  const at = n as unknown as { start: number; end: number };
  if (n.type === 'Comment' || n.type === 'StyleSheet') return;
  if (n.type === 'Text') {
    const text = String(n['data']).replace(/\s+/g, ' ').trim();
    if (/[A-Za-z]{2}/.test(text)) out.push(text);
    return;
  }
  if (n.type === 'Attribute' && UNREAD.test(String(n['name']))) return;
  if (n.type === 'ExpressionTag') {
    literals(`(${code.slice(at.start + 1, at.end - 1)})`, out);
    return;
  }
  for (const [key, value] of Object.entries(n)) {
    if (key === 'expression' || key === 'test') {
      const e = value as { start?: number; end?: number } | null;
      if (e && typeof e.start === 'number') literals(`(${code.slice(e.start, e.end)})`, out);
    } else if (typeof value === 'object') markup(value, code, out);
  }
}

/** Every text of one file a person could read. */
export function visible(name: string, code: string): string[] {
  const out: string[] = [];
  if (!name.endsWith('.svelte')) literals(code, out);
  else {
    const ast = parse(code, { modern: true });
    for (const script of [ast.module, ast.instance]) {
      const body = script?.content as unknown as { start: number; end: number } | undefined;
      if (body) literals(code.slice(body.start, body.end), out);
    }
    markup(ast.fragment, code, out);
  }
  return out;
}

describe('the words that are out', () => {
  const files = Object.entries(sources).filter(([name]) => !NOBODYS.some((r) => r.test(name)));

  it('looks at the app', () => {
    expect(files.length).toBeGreaterThan(100);
    expect(
      visible('x.svelte', '<script>const a = "In the house";</script><p title="The line is free">Go on</p>'),
    ).toEqual(['In the house', 'The line is free', 'Go on']);
    expect(
      visible(
        'x.ts',
        "console.warn('the line was lost'); new Error('no such house'); const c = { words: 'the reel' };",
      ),
    ).toEqual([]);
  });

  // A setting's description is a sentence, and ends like one: the rows stand under each other, and one that stops short
  // looks cut off.
  it('end every description of a setting', { timeout: 60_000 }, () => {
    const short = files.flatMap(([name, code]) =>
      [...code.matchAll(/<(?:Switch|Select|Stepper)\b[^>]*?\snote="([^"{]*)"/gs)]
        .filter((m) => !/[.?]$/.test(m[1]!))
        .map((m) => `${name}: ${JSON.stringify(m[1])}`),
    );
    expect(short).toEqual([]);
  });

  // Reading every file takes a while on a busy machine.
  it('are in no text a person reads', { timeout: 60_000 }, () => {
    const found = files.flatMap(([name, code]) =>
      visible(name, code).flatMap((text) =>
        OUT.filter(([re]) => re.test(text)).map(([, say]) => `${name}: ${JSON.stringify(text)} (say ${say})`),
      ),
    );
    expect(found).toEqual([]);
  });
});
