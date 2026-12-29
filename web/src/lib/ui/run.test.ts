// @vitest-environment node
/*
 * A menu does what its words said when it opened (menu.svelte.ts). A `run` that reads a component's state does what that
 * says at the press instead. So in every component the lines are made in its script, and a `run` there reads no `$state`,
 * `$derived` or `$props`: what it acts on is handed to the function that makes the lines.
 */
import { parse } from 'svelte/compiler';
import { describe, expect, it } from 'vitest';

const sources = import.meta.glob<string>(['../../**/*.svelte', '!../../kit/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
});

type Node = { type: string; [k: string]: unknown };
const isNode = (v: unknown): v is Node => typeof (v as Node | null)?.type === 'string';
const parts = (n: Node) => Object.values(n).flat().filter(isNode);
/** The names a pattern binds. */
function names(p: unknown): string[] {
  if (!isNode(p)) return [];
  if (p.type === 'Identifier') return [p.name as string];
  if (p.type === 'Property') return names(p.value);
  return parts(p).flatMap(names);
}
/** `$state`, `$state.raw`, `$derived`, `$derived.by`, `$props`. */
const isSignal = (init: unknown) => {
  const callee = isNode(init) && init.type === 'CallExpression' ? (init.callee as Node) : undefined;
  const rune = callee?.type === 'MemberExpression' ? (callee.object as Node) : callee;
  return ['$state', '$derived', '$props'].includes(rune?.name as string);
};
const isFunction = (n: unknown) => isNode(n) && /Function(Expression|Declaration)$/.test(n.type);
const runs = (n: Node) => n.type === 'Property' && (n.key as Node).name === 'run' && isFunction(n.value);

function each(n: Node, visit: (n: Node) => void): void {
  visit(n);
  parts(n).forEach((c) => each(c, visit));
}

/** Every signal of the script that a `run` in it reads, as "file: name". */
function reads(file: string, source: string): string[] {
  const root = parse(source, { modern: true }) as unknown as { instance?: { content: Node }; fragment: Node };
  const found: string[] = [];
  each(root.fragment, (n) => runs(n) && found.push(`${file}: a menu line is written in the markup`));
  const script = root.instance?.content;
  if (!script) return found;
  const signals = new Set<string>();
  each(script, (n) => {
    if (n.type === 'VariableDeclarator' && isSignal(n.init)) names(n.id).forEach((s) => signals.add(s));
  });
  const walk = (n: Node, bound: Set<string>, inRun: boolean) => {
    if (isFunction(n)) {
      bound = new Set([...bound, ...(n.params as unknown[]).flatMap(names)]);
      each(n.body as Node, (d) => d.type === 'VariableDeclarator' && names(d.id).forEach((s) => bound.add(s)));
    }
    if (inRun && n.type === 'Identifier' && signals.has(n.name as string) && !bound.has(n.name as string))
      found.push(`${file}: ${n.name as string}`);
    // What is not a read: the name of a member or a key, what is written to, and a function that is called.
    const skip = new Set<unknown>([
      n.type === 'MemberExpression' && !n.computed && n.property,
      n.type === 'Property' && !n.computed && !n.shorthand && n.key,
      n.type === 'AssignmentExpression' && (n.left as Node).type === 'Identifier' && n.left,
      n.type === 'CallExpression' && (n.callee as Node).type === 'Identifier' && n.callee,
    ]);
    const run = runs(n);
    for (const c of parts(n)) if (!skip.has(c)) walk(c, bound, inRun || (run && c === n.value));
  };
  walk(script, new Set(), false);
  return found;
}

describe('a line of a menu', () => {
  it('is found where it reads what may change while the menu is open', () => {
    const component = `<script>
      let { list } = $props();
      let open = $state(false);
      const more = () => [{ label: 'Delete', run: () => (remove(list), (open = false)) }];
      const fine = (list) => [{ label: 'Delete', run: () => remove(list) }];
    </script>
    <button onclick={() => menu.open([{ run: () => 1 }])}></button>`;
    expect(reads('x', component)).toEqual(['x: a menu line is written in the markup', 'x: list']);
  });
  it('reads nothing of the kind in any component', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(100);
    expect(Object.entries(sources).flatMap(([file, source]) => reads(file, source))).toEqual([]);
  });
});
