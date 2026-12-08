import { test } from 'vitest';
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { parse, resolveModule, scanSource as scan } from '../../internal/testspec/vitest.mjs';
import ts from 'typescript';
const scanSource = (file, source, ...rest) => scan(file, source, ts, ...rest);

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('finds imported aliases and modifiers without inheriting suite comments', () => {
  const source = `import { it as check, test, describe } from 'vitest';
// suite citation
describe('suite', () => {
  // spec: first
  check('first', () => {});
  test.skip.each([1, 2])('case %s', () => {});
});`;
  assert.deepEqual(scanSource('a.test.ts', source), [
    { file: 'a.test.ts', line: 5, end: 5, name: 'first', comments: [{ line: 4, text: '// spec: first' }] },
    { file: 'a.test.ts', line: 6, end: 6, name: 'case %s', comments: [] }
  ]);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('recognizes namespace, table templates, globals, and conditional declarations', () => {
  const source = `import * as vi from 'vitest';
vi.test.concurrent('namespace', () => {});
vi.it.each\`a | b\n1 | 2\`('template', () => {});
it.runIf(true)('global', () => {});
vi.test.each([1]).skipIf(false)('combined', () => {});`;
  assert.deepEqual(scanSource('a.test.ts', source).map(({ name }) => name), ['namespace', 'template', 'global', 'combined']);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('rejects aliases, computed access, unknown modifiers, and parse errors', () => {
  for (const source of [
    `import { test } from 'vitest'; const alias = test; alias('hidden', () => {});`,
    `import * as v from 'vitest'; v['test']('hidden', () => {});`,
    `import { test } from 'vitest'; test.something('hidden', () => {});`,
    `import { test } from 'vitest'; test('broken', () => {`,
    `const { test } = require('vitest'); test('hidden', () => {});`,
    `const v = await import('vitest'); v.test('hidden', () => {});`,
    `import v from 'vitest'; v.test('hidden', () => {});`
  ]) {
    assert.ok(scanSource('a.test.ts', source).some(record => record.error), source);
  }
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('ignores unrelated calls, strings, nested comments, and shadowed identifiers', () => {
  const source = `import { test } from 'vitest';
const text = "test('fake')";
function helper(test) { test('unrelated'); }
test('real', () => {
  // spec: body does not attribute declaration
});`;
  assert.deepEqual(scanSource('a.test.ts', source), [{ file: 'a.test.ts', line: 4, end: 6, name: 'real', comments: [] }]);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('blank lines detach comments and only the nearest contiguous group attaches', () => {
  const source = `import { test } from 'vitest';
// spec: detached

test('none', () => {});
// spec: older

// spec: attached
// second line
test('nearest', () => {});`;
  assert.deepEqual(scanSource('a.test.ts', source), [
    { file: 'a.test.ts', line: 4, end: 4, name: 'none', comments: [] },
    { file: 'a.test.ts', line: 9, end: 9, name: 'nearest', comments: [
      { line: 7, text: '// spec: attached' },
      { line: 8, text: '// second line' }
    ] }
  ]);
});

const names = records => records.map(record => record.error ? `error ${record.line}: ${record.error}` : `${record.line} ${record.name}`);
// modules builds a load(specifier) stub over in-memory relative modules, as the scanner's loader would.
const modules = files => specifier => files[specifier] === undefined ? undefined : parse(specifier.slice(2) + '.ts', files[specifier], ts);

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('selects Playwright declarations and skips suites, hooks, steps and annotations', () => {
  const source = `import { test, expect } from '@playwright/test';
import { test as pw } from '@playwright/test';
test.describe('suite', () => {
  test.beforeEach(async ({ page }) => {});
  test.describe.configure({ mode: 'serial' });
  test.use({ locale: 'en' });
  test('a', async ({ page }) => { await test.step('s', async () => {}); });
  test.describe.only('inner', () => {
    pw.only('b', async () => {});
    test.fixme('c', { tag: '@x' }, async () => {});
    test.fail.only('d', function () {});
  });
  test.skip(({ browserName }) => browserName === 'webkit', 'reason');
  test.skip(true, 'reason');
  test.fixme();
  test.slow();
  test.skip('e', async () => {});
});
run('helper', () => {});
const text = "test('fake', () => {})";`;
  assert.deepEqual(names(scanSource('a.spec.ts', source)), ['7 a', '9 b', '10 c', '11 d', '17 e']);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('binds Playwright default and namespace imports and fails closed on other calls', () => {
  assert.deepEqual(names(scanSource('a.spec.ts', `import test from '@playwright/test';\ntest('default', () => {});`)), ['2 default']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import * as pw from '@playwright/test';\npw.test('ns', () => {});\npw.expect(1).toBe(1);`)), ['2 ns']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test } from '@playwright/test';\ntest.each([1])('x', () => {});`)),
    ['error 2: unsupported Playwright test member: each']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test } from '@playwright/test';\ntest('no body');`)),
    ['error 2: Playwright test declaration requires a title and a function']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test } from '@playwright/test';\nconst t = test;\nt('hidden', () => {});`)),
    ['error 2: unsupported test alias or declaration; use a direct test call']);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('treats .extend bindings in the file as tests, chains and Vitest included', () => {
  const source = `import { test as base } from '@playwright/test';
import { test as vt } from 'vitest';
const one = base.extend({ a: 1 });
const two = one.extend<{ b: number }>({ b: 2 }).extend({});
const v = vt.extend({});
one('p1', () => {});
two.only('p2', () => {});
v('v1', () => {});
v.skip('v2', () => {});`;
  assert.deepEqual(names(scanSource('a.spec.ts', source)), ['6 p1', '7 p2', '8 v1', '9 v2']);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('follows one hop to a relative fixtures module and no further', () => {
  const load = modules({
    './fixtures': `import { test as base } from '@playwright/test';
const auth = base.extend({});
export const test = auth.extend({});
export { auth as authed };
export const plain = 1;`,
    './reexport': `export { test } from '@playwright/test';`,
    './listed': `import { test } from 'vitest';\nexport { test as it };`,
    './twohop': `import { test } from './fixtures';\nexport const test2 = test.extend({});\nexport { test };`
  });
  const source = `import { test, authed, plain } from './fixtures';
import { test as re } from './reexport';
import { it } from './listed';
test('f1', () => {});
authed.skip('f2', () => {});
re('f3', () => {});
it('f4', () => {});
plain('helper');`;
  assert.deepEqual(names(scanSource('e2e/a.spec.ts', source, load)), ['4 f1', '5 f2', '6 f3', '7 f4']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test, test2 } from './twohop';\ntest('x', () => {});\ntest2('y', () => {});`, load)), [
    "error 1: unsupported test wrapper: test from './twohop'; import test from vitest or @playwright/test, or from a repository-relative module exporting test.extend(...)"
  ]);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('fails closed on test or it imported from any other module', () => {
  const load = modules({ './helpers': `export const test = (name, fn) => fn();` });
  for (const [source, name, spec] of [
    [`import { test } from 'node:test';`, 'test', 'node:test'],
    [`import { it as check } from '@jest/globals';`, 'check', '@jest/globals'],
    [`import { test } from '$lib/fixtures';`, 'test', '$lib/fixtures'],
    [`import test from './fixtures';`, 'test', './fixtures'],
    [`import { test } from './helpers';`, 'test', './helpers'],
    [`import { test } from './missing';`, 'test', './missing'],
    [`import { test } from '@playwright/experimental-ct-svelte';`, 'test', '@playwright/experimental-ct-svelte']
  ]) {
    const records = scanSource('a.test.ts', `${source}\n${name}('hidden', () => {});`, load);
    assert.equal(records.length, 1, source);
    assert.deepEqual({ ...records[0] }, {
      file: 'a.test.ts', line: 1, wrapper: true,
      error: `unsupported test wrapper: ${name} from '${spec}'; import test from vitest or @playwright/test, or from a repository-relative module exporting test.extend(...)`
    }, source);
  }
  assert.deepEqual(scanSource('a.test.ts', `import { describe, helper } from './helpers';\nimport type { test } from './types';`, load), []);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('resolves relative modules inside the root only', () => {
  const root = path.join(mkdtempSync(path.join(tmpdir(), 'testspec-')), 'repo');
  // ../outside.ts exists beside the root, so only the root boundary keeps it unresolved.
  for (const file of ['e2e/fixtures.ts', 'e2e/dir/index.ts', 'e2e/esm.mts', 'e2e/plain.js', 'e2e/data.json', '../outside.ts', '../outsidedir/fixtures.ts']) {
    mkdirSync(path.dirname(path.join(root, file)), { recursive: true });
    writeFileSync(path.join(root, file), '');
  }
  // Symlinks: a file and a directory pointing outside the root, and one file pointing inside it.
  symlinkSync('../../outside.ts', path.join(root, 'e2e/linkfile.ts'));
  symlinkSync('../../outsidedir', path.join(root, 'e2e/linkdir'));
  symlinkSync('fixtures.ts', path.join(root, 'e2e/inside.ts'));
  const resolve = specifier => resolveModule(root, 'e2e/a.spec.ts', specifier);
  assert.deepEqual(['./fixtures', './fixtures.js', './dir', './esm.mjs', './plain.js', './nope', '../../outside', '..',
    './linkfile', './linkdir/fixtures', './inside', './data.json'].map(resolve),
    ['e2e/fixtures.ts', 'e2e/fixtures.ts', 'e2e/dir/index.ts', 'e2e/esm.mts', 'e2e/plain.js', undefined, undefined, undefined,
      undefined, undefined, 'e2e/inside.ts', undefined]);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('annotations never need citations, whatever their reason or condition expression', () => {
  const source = `import { test } from '@playwright/test';
const reason = 'known issue';
const skipper = ({ browserName }) => browserName === 'webkit';
test.skip(true, reason);
test.fixme(false, reason + '!');
test.fail(isCI, reason);
test.fail(skipper, \`\${reason} on CI\`);
test.skip(skipper);
test.skip('t1', handler);
test.fixme(\`t2 \${n}\`, async () => {});
test('t3', handler);
test.only(title, async () => {});
test(title, handler);`;
  assert.deepEqual(names(scanSource('a.spec.ts', source)), ['9 t1', '10 `t2 ${n}`', '11 t3', '12 title', '13 title']);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('a parse error in an imported fixtures module fails at the import', () => {
  const load = modules({
    './reexport': `export { test } from '@playwright/test';\nconst broken = ;`,
    './extended': `import { test as base } from '@playwright/test';\nexport const test = base.extend({});\nfunction (`
  });
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test } from './reexport';\n// spec: x\ntest('a', () => {});`, load)),
    ['error 1: parse error in imported module reexport.ts:2: Expression expected.']);
  assert.deepEqual(names(scanSource('a.spec.ts', `import { test } from './extended';\n// spec: x\ntest('a', () => {});`, load)),
    ['error 1: parse error in imported module extended.ts:3: Identifier expected.']);
  assert.equal(scanSource('a.spec.ts', `import { test } from './reexport';`, load)[0].wrapper, undefined);
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('a bound title with a named callback declares a test for every modifier and binding form', () => {
  const load = modules({ './fixtures': `import { test as base } from '@playwright/test';\nexport const test = base.extend({});` });
  const forms = [
    ['named', `import { test } from '@playwright/test';`, 'test'],
    ['aliased', `import { test as pw } from '@playwright/test';`, 'pw'],
    ['default', `import pw from '@playwright/test';`, 'pw'],
    ['namespace', `import * as pw from '@playwright/test';`, 'pw.test'],
    ['same-file extend', `import { test as base } from '@playwright/test';\nconst pw = base.extend({});`, 'pw'],
    ['one-hop fixture', `import { test as pw } from './fixtures';`, 'pw']
  ];
  for (const [label, imports, t] of forms) {
    const header = `${imports}\nconst title = 'valid';\nconst handler = async () => {};\nfunction named() {}\n`;
    const start = header.split('\n').length; // line of the first call
    const calls = [
      `${t}.only(title, handler);`,
      `${t}.skip(title, handler);`,
      `${t}.fixme(title, named);`,
      `${t}.fail(title, handler);`,
      `${t}.fail.only(title, handler);`,
      `${t}.skip(title, { tag: '@slow' }, handler);`,
      `${t}.fixme(title, { annotation: { type: 'issue' } }, named);`,
      `${t}.fail(title, details, handler);`,
      `${t}.only(title, details, handler);`
    ];
    const records = scanSource('a.spec.ts', header + calls.join('\n'), load);
    assert.deepEqual(names(records), calls.map((_, i) => `${start + i} title`), label);
  }
});

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
test('skip, fixme and fail overloads: declarations, annotations and calls that fail closed', () => {
  const source = `import { test } from '@playwright/test';
import { importedTitle, importedHandler, isMobile, REASON } from './elsewhere';
const title = 'valid';
const alias = title;
const handler = async () => {};
const reason = 'known issue';
const condition = ({ browserName }) => browserName === 'webkit';
function named() {}
test.skip(title, handler);
test.fixme('literal', named);
test.fail(title + ' suffix', importedHandler);
test.skip(importedTitle, async () => {});
test.fixme(alias, handler);
test.only(importedTitle, importedHandler);
test.skip(importedTitle, { tag: '@x' }, importedHandler);
test.fixme(importedTitle, named);
test.skip(true, reason);
test.fixme(!isMobile, REASON);
test.fail(isMobile, reason);
test.skip(condition, REASON);
test.fixme(named);
test.fail(isMobile === true, \`\${reason}!\`);
test.skip(isMobile === true, REASON);
test.skip(isMobile);
test.skip();
test.skip(isMobile, REASON);
test.fixme(importedTitle, importedHandler);
test.fail('title', 'reason');
test.skip(condition, handler);
test.only(importedTitle);`;
  const ambiguous = member => `cannot tell whether test.${member}(...) declares a test or annotates one: use a string title or a function body for a test, or a boolean or callback condition with a string reason for an annotation`;
  assert.deepEqual(names(scanSource('a.spec.ts', source)), [
    '9 title', '10 literal', "11 title + ' suffix'", '12 importedTitle', '13 alias', '14 importedTitle', '15 importedTitle', '16 importedTitle',
    `error 26: ${ambiguous('skip')}`,
    `error 27: ${ambiguous('fixme')}`,
    `error 28: ${ambiguous('fail')}`,
    `error 29: ${ambiguous('skip')}`,
    'error 30: Playwright test.only declaration requires a title and a function'
  ]);
});
