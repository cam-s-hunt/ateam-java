import { createRequire } from 'node:module';
import { existsSync, readFileSync, realpathSync, statSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const modifiers = new Set(['skip', 'only', 'todo', 'fails', 'concurrent', 'sequential']);
const factories = new Set(['each', 'for', 'skipIf', 'runIf']);
// Playwright: declaration modifiers, and members that never declare a test (#351, design D5).
const pwModifiers = new Set(['only', 'skip', 'fixme', 'fail']);
const pwMembers = new Set(['describe', 'beforeEach', 'afterEach', 'beforeAll', 'afterAll', 'step', 'use', 'extend', 'info', 'setTimeout', 'slow', 'expect']);
const frameworks = { vitest: ['it', 'test'], '@playwright/test': ['test'] };
const label = { vitest: 'Vitest', '@playwright/test': 'Playwright' };

// bindings finds the framework test bindings of one file: framework imports, consts bound to a
// test with .extend(...) applied, and, when load is given, named imports from a relative module
// whose export is one of those (one hop: the module's own relative imports are not followed).
// Returns symbol -> framework maps plus the import diagnostics; consumed collects the references
// that .extend initializers use, so they are not reported as aliases.
function bindings(sf, ts, checker, load, consumed) {
  // A file the checker cannot bind (no source extension) has no symbols; never key a map by undefined.
  const tests = new Map();
  const namespaces = new Map();
  const problems = [];
  const bind = (map, node, framework) => { const target = checker.getSymbolAtLocation(node); if (target) map.set(target, framework); };
  const symbol = node => checker.getSymbolAtLocation(node);
  for (const statement of sf.statements) {
    if (!ts.isImportDeclaration(statement)) continue;
    const spec = statement.moduleSpecifier.text;
    const clause = statement.importClause;
    if (!clause || clause.isTypeOnly) continue;
    const names = frameworks[spec];
    const bindings = clause.namedBindings;
    if (names) {
      if (clause.name && spec === 'vitest') problems.push([clause.name, 'unsupported default Vitest import; use named or namespace imports']);
      if (clause.name && spec !== 'vitest') bind(tests, clause.name, spec); // Playwright's default export is test
      if (bindings && ts.isNamespaceImport(bindings)) bind(namespaces, bindings.name, spec);
      if (bindings && ts.isNamedImports(bindings)) {
        for (const element of bindings.elements) {
          if (names.includes((element.propertyName ?? element.name).text)) bind(tests, element.name, spec);
        }
      }
      continue;
    }
    const relative = spec.startsWith('./') || spec.startsWith('../');
    const wrapper = (node, name) => problems.push([node, `unsupported test wrapper: ${name} from '${spec}'; import test from vitest or @playwright/test, or from a repository-relative module exporting test.extend(...)`, true]);
    if (clause.name && ['it', 'test'].includes(clause.name.text)) wrapper(clause.name, clause.name.text);
    if (!bindings || !ts.isNamedImports(bindings)) continue;
    for (const element of bindings.elements) {
      if (element.isTypeOnly) continue;
      const imported = (element.propertyName ?? element.name).text;
      const module = relative && load ? load(spec) : undefined;
      const broken = module?.sf.parseDiagnostics[0];
      if (broken) {
        // No attribution decision from a partially parsed module (#730 review).
        const at = module.sf.getLineAndCharacterOfPosition(broken.start ?? 0).line + 1;
        problems.push([statement.moduleSpecifier, `parse error in imported module ${module.sf.fileName}:${at}: ${ts.flattenDiagnosticMessageText(broken.messageText, '\n')}`]);
        break;
      }
      const framework = exported(module, imported, ts);
      if (framework) bind(tests, element.name, framework);
      else if (['it', 'test'].includes(imported) || ['it', 'test'].includes(element.name.text)) wrapper(element.name, element.name.text);
    }
  }
  // testRef returns the framework of a direct test reference: a bound identifier or ns.test.
  const testRef = (node, refs) => {
    if (ts.isIdentifier(node) && tests.has(symbol(node))) { refs.push(node); return tests.get(symbol(node)); }
    if (ts.isPropertyAccessExpression(node) && ts.isIdentifier(node.expression)) {
      const framework = namespaces.get(symbol(node.expression));
      if (framework && frameworks[framework].includes(node.name.text)) { refs.push(node.expression); return framework; }
    }
    return undefined;
  };
  // extended returns the framework of <test>.extend(...), chains of .extend included.
  const extended = (node, refs) => {
    while (ts.isParenthesizedExpression(node) || ts.isAsExpression(node) || ts.isSatisfiesExpression?.(node) || ts.isNonNullExpression(node)) node = node.expression;
    if (!ts.isCallExpression(node) || !ts.isPropertyAccessExpression(node.expression) || node.expression.name.text !== 'extend') return undefined;
    return testRef(node.expression.expression, refs) ?? extended(node.expression.expression, refs);
  };
  const declarations = [];
  const collect = node => {
    if (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && node.initializer &&
        ts.isVariableDeclarationList(node.parent) && node.parent.flags & ts.NodeFlags.Const) declarations.push(node);
    ts.forEachChild(node, collect);
  };
  collect(sf);
  // Each pass binds the consts whose base is already bound; a chain of n consts needs n passes.
  for (let changed = true; changed;) {
    changed = false;
    for (const declaration of declarations) {
      const target = symbol(declaration.name);
      if (!target || tests.has(target)) continue;
      const refs = [];
      const framework = extended(declaration.initializer, refs);
      if (framework) {
        tests.set(target, framework);
        refs.forEach(ref => consumed?.add(ref));
        changed = true;
      }
    }
  }
  return { tests, namespaces, problems, symbol };
}

// exported returns the framework of the test a loaded module exports under name, or undefined:
// an exported const bound to a framework test with .extend(...), an export list naming such a
// binding or a framework import, or a re-export of the framework test itself.
function exported(module, name, ts) {
  if (!module) return undefined;
  const { sf, checker } = module;
  const { tests, symbol } = module.bound ??= bindings(sf, ts, checker);
  for (const statement of sf.statements) {
    if (ts.isVariableStatement(statement) && statement.modifiers?.some(m => m.kind === ts.SyntaxKind.ExportKeyword)) {
      for (const declaration of statement.declarationList.declarations) {
        if (ts.isIdentifier(declaration.name) && declaration.name.text === name) return tests.get(symbol(declaration.name));
      }
    }
    if (!ts.isExportDeclaration(statement) || statement.isTypeOnly || !statement.exportClause || !ts.isNamedExports(statement.exportClause)) continue;
    for (const element of statement.exportClause.elements) {
      if (element.name.text !== name) continue;
      if (statement.moduleSpecifier) {
        const names = frameworks[statement.moduleSpecifier.text];
        return names?.includes((element.propertyName ?? element.name).text) ? statement.moduleSpecifier.text : undefined;
      }
      return tests.get(checker.getExportSpecifierLocalTargetSymbol(element));
    }
  }
  return undefined;
}

// parse builds a single-file syntax tree and checker; nothing outside the file is resolved.
export function parse(file, source, ts) {
  const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true);
  const host = {
    getSourceFile: name => name === file ? sf : undefined,
    getDefaultLibFileName: () => '', writeFile: () => {}, getCurrentDirectory: () => '',
    getDirectories: () => [], fileExists: name => name === file,
    readFile: name => name === file ? source : undefined,
    getCanonicalFileName: name => name, useCaseSensitiveFileNames: () => true,
    getNewLine: () => '\n'
  };
  const checker = ts.createProgram([file], { noLib: true, noResolve: true, allowJs: true }, host).getTypeChecker();
  return { sf, checker };
}

// Parse declarations rather than searching source text, so strings and callback
// comments cannot satisfy attribution. Imports are resolved by local symbols;
// load(specifier) returns the parsed relative module a test file imports, or undefined.
// Runtime-built wrappers and dynamic alias construction are deliberately unsupported.
export function scanSource(file, source, ts, load) {
  const { sf, checker } = parse(file, source, ts);
  const records = [];
  const consumed = new Set();
  const line = node => sf.getLineAndCharacterOfPosition(typeof node === 'number' ? node : node.getStart(sf)).line + 1;
  const error = (node, message, wrapper) => records.push({ file, line: line(node), error: message, ...(wrapper && { wrapper }) });
  for (const diagnostic of sf.parseDiagnostics) error(diagnostic.start ?? 0, ts.flattenDiagnosticMessageText(diagnostic.messageText, '\n'));
  if (records.length) return records;
  const { tests, namespaces, problems, symbol } = bindings(sf, ts, checker, load, consumed);
  for (const [node, message, wrapper] of problems) error(node, message, wrapper);
  // base returns the framework of a test identifier; an unbound it/test is a Vitest global.
  function base(node) {
    if (!ts.isIdentifier(node)) return undefined;
    if (ts.isPropertyAccessExpression(node.parent) && node.parent.name === node) return undefined;
    const target = symbol(node);
    return tests.get(target) ?? (!target && ['it', 'test'].includes(node.text) ? 'vitest' : undefined);
  }
  function chain(node) {
    const framework = base(node);
    if (framework) return { refs: [node], props: [], configured: false, framework };
    if (ts.isPropertyAccessExpression(node)) {
      const space = ts.isIdentifier(node.expression) && namespaces.get(symbol(node.expression));
      if (space && frameworks[space].includes(node.name.text)) {
        return { refs: [node.expression], props: [], configured: false, framework: space };
      }
      const inner = chain(node.expression);
      if (inner) return { ...inner, props: [...inner.props, node.name.text], configured: false };
    }
    if (ts.isCallExpression(node) || ts.isTaggedTemplateExpression(node)) {
      const expression = ts.isCallExpression(node) ? node.expression : node.tag;
      const inner = chain(expression);
      if (inner && inner.framework === 'vitest' && factories.has(inner.props.at(-1))) return { ...inner, configured: true };
    }
    return undefined;
  }
  function declare(node) {
    const title = node.arguments[0];
    const name = title && (ts.isStringLiteralLike(title) ? title.text : title.getText(sf));
    if (!name) return error(node, 'test declaration requires a name');
    const ranges = ts.getLeadingCommentRanges(source, node.getFullStart()) ?? [];
    const comments = [];
    let nextStart = node.getStart(sf);
    for (const range of [...ranges].reverse()) {
      if (line(nextStart) - line(range.end) > 1) break;
      comments.unshift({ line: line(range.pos), text: source.slice(range.pos, range.end) });
      nextStart = range.pos;
    }
    records.push({ file, line: line(node), end: line(node.getEnd()), name, comments });
  }
  // shape tells what an argument is from its syntax: 'string', 'function', 'boolean', or
  // undefined when unknown. A const or function declared in this file is followed (bounded, so a
  // const initialized from another const resolves); imports, parameters and calls stay unknown.
  function shape(node, depth = 0) {
    while (ts.isParenthesizedExpression(node) || ts.isAsExpression(node) || ts.isSatisfiesExpression?.(node) || ts.isNonNullExpression(node)) node = node.expression;
    if (ts.isStringLiteralLike(node) || ts.isTemplateExpression(node)) return 'string';
    if (ts.isArrowFunction(node) || ts.isFunctionExpression(node)) return 'function';
    if (node.kind === ts.SyntaxKind.TrueKeyword || node.kind === ts.SyntaxKind.FalseKeyword) return 'boolean';
    if (ts.isPrefixUnaryExpression(node) && node.operator === ts.SyntaxKind.ExclamationToken) return 'boolean';
    if (ts.isBinaryExpression(node)) {
      const op = node.operatorToken.kind;
      if (op === ts.SyntaxKind.PlusToken) return shape(node.left, depth) === 'string' || shape(node.right, depth) === 'string' ? 'string' : undefined;
      return comparisons.has(op) ? 'boolean' : undefined;
    }
    if (ts.isIdentifier(node) && depth < 4) {
      const declaration = symbol(node)?.valueDeclaration;
      if (declaration && ts.isFunctionDeclaration(declaration)) return 'function';
      if (declaration && ts.isVariableDeclaration(declaration) && declaration.initializer &&
          ts.isVariableDeclarationList(declaration.parent) && declaration.parent.flags & ts.NodeFlags.Const) {
        return shape(declaration.initializer, depth + 1);
      }
    }
    return undefined;
  }
  const comparisons = new Set([ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.EqualsEqualsEqualsToken,
    ts.SyntaxKind.ExclamationEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.LessThanToken,
    ts.SyntaxKind.GreaterThanToken, ts.SyntaxKind.LessThanEqualsToken, ts.SyntaxKind.GreaterThanEqualsToken,
    ts.SyntaxKind.InstanceOfKeyword, ts.SyntaxKind.InKeyword]);
  // playwright classifies a call on a Playwright test by Playwright's overloads. Declarations:
  // test(title, [details,] body) and its only/skip/fixme/fail forms. Annotations: skip, fixme and
  // fail with no arguments, a condition or callback alone, or a condition or callback and a
  // reason. Members in pwMembers are neither; any other member fails closed.
  // - plain test, anything with only, and any three-argument call have no annotation overload;
  // - a call with fewer than two arguments is an annotation;
  // - with two, a string title or a function body is evidence of a declaration, and a callback
  //   or boolean condition or a string reason of an annotation; with neither, or both, the call
  //   fails closed rather than guess (#730 review rounds 1 and 2).
  function playwright(node, props) {
    if (pwMembers.has(props[0])) return;
    const unknown = props.find(prop => !pwModifiers.has(prop));
    if (unknown) return error(node, `unsupported Playwright test member: ${unknown}`);
    const args = node.arguments;
    const member = ['test', ...props].join('.');
    if (!props.length || props.includes('only') || args.length >= 3) {
      if (args.length >= 2 && shape(args[0]) !== 'function') return declare(node);
      return error(node, `Playwright ${member} declaration requires a title and a function`);
    }
    if (args.length < 2) return;
    const [first, second] = args.map(arg => shape(arg));
    const declaration = first === 'string' || second === 'function';
    const annotation = first === 'function' || first === 'boolean' || second === 'string';
    if (declaration && !annotation) return declare(node);
    if (annotation && !declaration) return;
    error(node, `cannot tell whether ${member}(...) declares a test or annotates one: use a string title or a function body for a test, or a boolean or callback condition with a string reason for an annotation`);
  }
  function visit(node) {
    if (ts.isImportDeclaration(node)) return;
    if (ts.isCallExpression(node)) {
      if ((node.expression.kind === ts.SyntaxKind.ImportKeyword ||
          (ts.isIdentifier(node.expression) && node.expression.text === 'require')) &&
          node.arguments.some(arg => ts.isStringLiteralLike(arg) && frameworks[arg.text])) {
        error(node, `unsupported dynamic ${label[node.arguments.find(arg => ts.isStringLiteralLike(arg) && frameworks[arg.text]).text]} import; use static named or namespace imports`);
      }
      const found = chain(node.expression);
      if (found) {
        found.refs.forEach(ref => consumed.add(ref));
        if (found.framework !== 'vitest') playwright(node, found.props);
        // A factory invocation is part of the outer declaration, not a test; .extend makes a binding.
        else if (!(factories.has(found.props.at(-1)) && !found.configured) && found.props[0] !== 'extend') {
          const unknown = found.props.find(prop => !modifiers.has(prop) && !factories.has(prop));
          if (unknown) error(node, `unsupported Vitest modifier: ${unknown}`);
          else declare(node);
        }
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);
  function checkUses(node) {
    if (ts.isImportDeclaration(node) || ts.isExportSpecifier(node)) return;
    if (ts.isIdentifier(node) && !consumed.has(node) && !(ts.isVariableDeclaration(node.parent) && node.parent.name === node)) {
      const space = namespaces.get(symbol(node));
      if (base(node)) error(node, 'unsupported test alias or declaration; use a direct test call');
      else if (space) {
        const parent = node.parent;
        if (!ts.isPropertyAccessExpression(parent) || parent.expression !== node || frameworks[space].includes(parent.name.text)) {
          error(node, `unsupported ${label[space]} namespace use; use a direct .test call`);
        }
      }
    }
    ts.forEachChild(node, checkUses);
  }
  checkUses(sf);
  return records.sort((a, b) => a.line - b.line);
}

// findUp walks from a repository-relative file's directory to the root, returning the first
// directory where has(dir) holds. Paths stay as written, so an in-root symlink counts, and
// nothing above the root, NODE_PATH or a global folder is ever consulted (#350).
export function findUp(root, file, has) {
  const top = path.resolve(root);
  for (let dir = path.dirname(path.resolve(top, file)); dir === top || dir.startsWith(top + path.sep); dir = path.dirname(dir)) {
    if (has(dir)) return dir;
    if (dir === top) break;
  }
  return undefined;
}

// loadTypeScript returns the typescript module reachable from file, or undefined.
export function loadTypeScript(root, file) {
  const dir = findUp(root, file, d => existsSync(path.join(d, 'node_modules', 'typescript', 'package.json')));
  if (!dir) return undefined;
  const install = path.join(dir, 'node_modules', 'typescript');
  return createRequire(path.join(install, 'package.json'))(install);
}

const sourceExts = ['.ts', '.tsx', '.mts', '.cts', '.js', '.jsx', '.mjs', '.cjs'];
const tsFor = { '.js': ['.ts', '.tsx'], '.jsx': ['.tsx'], '.mjs': ['.mts'], '.cjs': ['.cts'] };

// resolveModule returns the repository-relative file a relative specifier in file names, or
// undefined: the path as written, a TypeScript source for a .js specifier, the path plus a
// source extension, or its folder's index file; only JS/TS sources are read. A path leaving
// the root, as written or through a file or directory symlink, is never resolved (#730 review).
export function resolveModule(root, file, specifier) {
  const top = path.resolve(root);
  const target = path.resolve(top, path.dirname(file), specifier);
  if (!target.startsWith(top + path.sep)) return undefined;
  const ext = path.extname(target);
  const candidates = [target, ...(tsFor[ext] ?? []).map(alt => target.slice(0, -ext.length) + alt),
    ...sourceExts.map(alt => target + alt), ...sourceExts.map(alt => path.join(target, 'index' + alt))];
  const found = candidates.find(candidate => {
    try { return sourceExts.includes(path.extname(candidate)) && statSync(candidate).isFile(); } catch { return false; }
  });
  if (!found) return undefined;
  const real = realpathSync(found);
  const realTop = realpathSync(top);
  return real.startsWith(realTop + path.sep) ? path.relative(top, found) : undefined;
}

if (process.argv[1] === '-' || (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url))) {
  const [root, ...files] = process.argv.slice(2);
  // Missing parser installation is an infrastructure failure, not a source diagnostic:
  // report every package folder that lacks one, and exit 3 so the caller exits 2.
  const missing = new Map();
  const parsers = new Map(files.map(file => {
    const ts = loadTypeScript(root, file);
    if (!ts) {
      const pkg = findUp(root, file, d => existsSync(path.join(d, 'package.json')));
      const rel = pkg ? path.relative(path.resolve(root), pkg) || '.' : '.';
      if (!missing.has(rel)) missing.set(rel, file);
    }
    return [file, ts];
  }));
  if (missing.size) {
    for (const [dir, file] of [...missing].sort()) {
      process.stderr.write(`typescript is not installed for ${file}: run npm ci in ${dir}\n`);
    }
    process.exit(3);
  }
  const modules = new Map(); // repository-relative path -> parsed module, read once per scan
  const loader = (file, ts) => specifier => {
    const target = resolveModule(root, file, specifier);
    if (!target) return undefined;
    if (!modules.has(target)) modules.set(target, parse(target, readFileSync(path.join(root, target), 'utf8'), ts));
    return modules.get(target);
  };
  const records = files.flatMap(file => {
    const ts = parsers.get(file);
    try { return scanSource(file, readFileSync(path.join(root, file), 'utf8'), ts, loader(file, ts)); }
    catch (err) { return [{ file, line: 1, error: err.message }]; }
  });
  process.stdout.write(JSON.stringify(records));
}
