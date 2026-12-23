/*
 * Replay the authority's own test rows for every rule cohere registers from ESLint, eslint-plugin-react,
 * eslint-plugin-react-hooks or typescript-eslint, through ESLint's Linter, and write each row with the
 * authority's verdict, so cohere's rules can be measured against the people who defined them (#jjfa7qb,
 * #1mcvp3r).
 *
 *     node internal/typescript_language/tools/eslint_corpus/extract.mjs --family <family> --eslint-home <directory> \
 *         --out internal/typescript_language/registry/testdata/<family>-corpus/<package>-<version>
 *
 * `--family` is `core` (the default), `eslint-plugin-react`, `eslint-plugin-react-hooks` or
 * `typescript-eslint`. `--eslint-home` is any directory whose node_modules resolves `eslint`,
 * `@typescript-eslint/parser` and the family's own package: the plugin, or for core `globals`, at the version
 * ESLint's package.json asks for, which ESLint's tests take their sets of global names from. The tool reads
 * the installed package's version, fetches that version's tests from GitHub once into `--cache` (default: the
 * system's temporary directory), and writes `<out>/<rule>.json` per rule.
 *
 * For typescript-eslint, `--tests-version` reads another version's tests with the installed build: the
 * corpus's rows under an older build's verdicts, which is how testdata/typescript-eslint-corpus's
 * upstream-changes.json was recorded, with the 8.67.0 build the ports were measured against.
 *
 * This is a regeneration tool, and nothing runs it. The rows it writes are committed, pinned to the
 * version, and `TestCohereAgreesWithEsLintsCorpora` replays the committed rows: a measurement that had to
 * be re-fetched to re-run would be one whose source can vanish. Re-extracting for a new version is a
 * deliberate act, and the test's row count says whether anything was lost on the way.
 *
 * # Why the authority's tests and not oxc's
 *
 * Most of the catalog was ported while oxlint was the gate, and the brief then was "where oxc and
 * another implementation disagree, oxc wins". oxc is a reimplementation, and where it differs from the
 * definition it may simply be wrong: a hook inside a `try` that provably cannot throw is reported by
 * oxc and not by ESLint, and ESLint is right. ESLint's corpus encodes what the rule's authors believe
 * it does, so replaying it finds every place a port inherited a reimplementation's answer.
 *
 * # How a row is run
 *
 * Every core row runs as Case.ts under the TypeScript parser, in both linters, so both see the same
 * text in the same mode: a module, or the source type its test gives it, which a row records where it is
 * not a module. Every React row runs as Case.tsx. That costs the rows that only parse under another
 * parser, and each of those is written out as skipped with its reason rather than dropped: a corpus
 * that silently shrank would read as a rule that agreed.
 *
 * typescript-eslint's rows run as its RuleTester runs them: file.ts, or react.tsx for a JSX row, in its
 * own fixtures directory, and a row of a type-aware tester with the program that directory's tsconfig
 * builds, through the project service unless the row names a project. The fixtures are vendored beside
 * the rows, so cohere builds its program from the same files.
 *
 * A test file is run with `RuleTester` replaced by a recorder, which is how its rows are read without
 * re-implementing the file's own construction of them: several build rows in loops or through
 * `unIndent`. Rows that configure ESLint globals are flagged, because cohere asks the checker what a
 * name is and has no counterpart for that configuration, and a plugin row's settings and parser options
 * are recorded with it for the same reason. A row given a browser's globals says so instead, because that
 * set does have a counterpart: the DOM library, which cohere's replay gives those rows. One that sets names
 * of its own as well is flagged too.
 *
 * # What a row records
 *
 * Each finding is its message id and its offsets. A row of a rule the authority declares fixable that
 * has findings also records `output`, the source after one pass of the row's fixes, which is what
 * ESLint's RuleTester asserts as a row's `output`: SourceCodeFixer over the row's messages, once. It is
 * null where the rule fixed nothing on the row, RuleTester's own spelling for "no autofix", so a row
 * cohere fixes and ESLint does not is as visible as the reverse. typescript-eslint's tester asserts
 * the source after every pass instead; the corpus records the first pass for every family, the one a
 * single run of cohere's fix pass is compared with.
 *
 * A row where some finding offers suggestions also records `suggestions`, one list per finding in the
 * order of `eslint`, empty for a finding that offers none. Each suggestion is its message id, or its
 * `desc` where the rule gave it no id, and `output`, the source with that one suggestion applied, which
 * is what RuleTester asserts as a suggestion's output: SourceCodeFixer over the suggestion alone. A row
 * without the field offered no suggestion on any finding.
 */

import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, realpathSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import * as NodeOperatingSystem from 'node:os';
import * as NodePath from 'node:path';
import { parseArgs } from 'node:util';

const { values: argumentValues } = parseArgs({
    options: {
        family: { type: 'string', default: 'core' },
        'eslint-home': { type: 'string' },
        out: { type: 'string' },
        cache: { type: 'string', default: NodeOperatingSystem.tmpdir() },
        rule: { type: 'string' },
        cohere: { type: 'string', default: 'cohere' },
        'tests-version': { type: 'string' },
    },
});
if(!argumentValues['eslint-home'] || !argumentValues.out) {
    throw new Error('name --eslint-home (a directory that resolves eslint) and --out (where the rows go)');
}
// Absolute, since typescript-eslint's family works from inside its fixtures directory
argumentValues.out = NodePath.resolve(argumentValues.out);
argumentValues.cache = NodePath.resolve(argumentValues.cache);

// Resolved from ESLint's real location, so its own dependencies resolve the way they do for ESLint under pnpm
const homeRequire = createRequire(NodePath.join(NodePath.resolve(argumentValues['eslint-home']), 'package.json'));
const eslintDirectory = realpathSync(NodePath.dirname(homeRequire.resolve('eslint/package.json')));
const eslintRequire = createRequire(NodePath.join(eslintDirectory, 'package.json'));
const { Linter } = eslintRequire('eslint');
const eslintVersion = eslintRequire('./package.json').version;
const typeScriptParser = homeRequire('@typescript-eslint/parser');
// What RuleTester applies a row's fixes with, which ESLint does not export, so it is read from ESLint's own file
const SourceCodeFixer = eslintRequire('./lib/linter/source-code-fixer.js');
const { builtinRules } = eslintRequire('eslint/use-at-your-own-risk');

// Rows too large to vendor, by key, each naming the cohere test that builds and runs it instead. Such a row
// is written skipped, its code cut to its first line's opening and its key kept, so the row count holds and
// the row stays findable. A row over largestVendoredRow that is not listed stops the extract, so the next one
// is a decision rather than a 2 MB diff.
const largestVendoredRow = 64 * 1024;
const runElsewhere = new Map([
    [
        // prefer-template's linear-time row: a string of a million backslashes concatenated with an identifier
        '0cc4e65952cc',
        "a performance row of 1000009 characters, which core's prefer_template_test.go runs as invalid-69, built there with strings.Repeat",
    ],
]);

// JSON text in ASCII, because several unicode rules test lone surrogates on purpose
function asciiJson(value) {
    return JSON.stringify(value).replace(
        /[\u007f-\uffff]/gu,
        (character) => '\\u' + character.charCodeAt(0).toString(16).padStart(4, '0'),
    );
}

// A row's key as the corpus test computes it: the code and the options as Go re-encodes them from the
// vendored row, which keeps the file's ASCII escapes and escapes <, > and & as well
function rowKey(code, options) {
    const encoded = options?.length
        ? asciiJson(options).replace(
              /[<>&]/gu,
              (character) => '\\u' + character.charCodeAt(0).toString(16).padStart(4, '0'),
          )
        : 'null';
    return createHash('sha256')
        .update(code + '\u0000' + encoded)
        .digest('hex')
        .slice(0, 12);
}

// Fetches a GitHub archive of one tag or commit once into the cache, unpacking only the paths named
function fetchArchive(repository, reference, directoryName, paths) {
    const archive = NodePath.join(argumentValues.cache, `${directoryName}.tar.gz`);
    mkdirSync(argumentValues.cache, { recursive: true });
    execFileSync('curl', ['-sSfL', '-o', archive, `https://github.com/${repository}/archive/${reference}.tar.gz`]);
    execFileSync('tar', [
        'xzf',
        archive,
        '-C',
        argumentValues.cache,
        ...paths.map((path) => `${directoryName}/${path}`),
    ]);
}

// unIndent from ESLint's tests/_utils, which the test files build rows with
function unIndent(strings, ...values) {
    const text = strings.map((part, index) => (index === 0 ? part : values[index - 1] + part)).join('');
    const lines = text
        .replace(/^\n/u, '')
        .replace(/\n\s*$/u, '')
        .split('\n');
    const indents = lines.filter((line) => line.trim()).map((line) => line.match(/ */u)[0].length);
    const minimumIndent = Math.min(...indents);
    return lines.map((line) => line.slice(minimumIndent)).join('\n');
}

// A RuleTester that records each run rather than testing it, pushing onto runs
function recordingRuleTester(runs) {
    return class RuleTester {
        constructor(configuration) {
            this.configuration = configuration ?? {};
        }
        run(name, rule, tests) {
            runs.push({ name, rule, base: this.configuration, definedRules: { ...this.definedRules }, tests });
        }
        // A helper rule a row turns on with an inline comment, which typescript-eslint's tester serves
        defineRule(name, rule) {
            this.definedRules = { ...this.definedRules, [name]: rule };
        }
        static setDefaultConfig() {}
        static only(item) {
            return item;
        }
    };
}

// Runs a CommonJS test file's text with require shimmed, as the file's own module, with the globals given
function runModule(text, path, shimmedRequire, globals = {}) {
    const module = { exports: {} };
    new Function('require', '__dirname', '__filename', 'module', 'exports', ...Object.keys(globals), text)(
        shimmedRequire,
        NodePath.dirname(path),
        path,
        module,
        module.exports,
        ...Object.values(globals),
    );
    return module.exports;
}

// A test framework's functions run at once, so the rows a test file builds inside them are recorded,
// and its assertions on anything else do nothing
const testFramework = {
    describe: Object.assign((_name, body) => body?.(), {
        each: (cases) => (_name, body) => cases.forEach((testCase) => body(...[].concat(testCase))),
        for: (cases) => (_name, body) => cases.forEach((testCase) => body(testCase)),
    }),
    it: Object.assign((_name, body) => body?.(), {
        each: (cases) => (_name, body) => cases.forEach((testCase) => body(...[].concat(testCase))),
    }),
    test: (_name, body) => body?.(),
    expect: () => new Proxy(() => {}, { get: () => () => {} }),
    beforeAll: () => {},
    afterAll: () => {},
    beforeEach: () => {},
    afterEach: () => {},
};

// A plain object's keys merged deeply, as RuleTester merges a row's parser options over its tester's
function deepMerge(base, over) {
    if(over === undefined) return base;
    if(base === undefined || typeof base !== 'object' || typeof over !== 'object' || base === null || over === null)
        return over;
    if(Array.isArray(base) || Array.isArray(over)) return over;
    const merged = { ...base };
    for(const [key, value] of Object.entries(over)) merged[key] = deepMerge(base[key], value);
    return merged;
}

/*
 * The families. Each names its rules' prefix in cohere, where its tests come from, how a test file is
 * read into rows, and how a row is configured for ESLint's Linter. A row a family cannot run under the
 * TypeScript parser carries `skipped` from the family, before ESLint sees it.
 */

const family = argumentValues.family;
const families = {
    core: coreFamily,
    'eslint-plugin-react': reactFamily,
    'eslint-plugin-react-hooks': reactHooksFamily,
    'typescript-eslint': typeScriptEslintFamily,
};
if(!families[family]) throw new Error(`--family is one of ${Object.keys(families).join(', ')}`);
const familyDefinition = families[family]();

// ESLint's core rules, whose tests are ESLint's own tests/lib/rules
function coreFamily() {
    // ESLint's tests are not in the npm package, so the tag's source is fetched once and kept
    const rulesDirectory = NodePath.join(argumentValues.cache, `eslint-${eslintVersion}`, 'tests', 'lib', 'rules');
    if(!existsSync(rulesDirectory)) {
        fetchArchive('eslint/eslint', `refs/tags/v${eslintVersion}`, `eslint-${eslintVersion}`, ['tests']);
    }
    const globals = homeRequire('globals');
    const browserNames = Object.keys(globals.browser);
    return {
        version: eslintVersion,
        prefix: '',
        testFiles: (ruleName) => [NodePath.join(rulesDirectory, `${ruleName}.js`)].filter(existsSync),
        meta: (ruleName) => builtinRules.get(ruleName)?.meta,
        recordedRuns(ruleName, testPath) {
            const runs = [];
            const RuleTester = recordingRuleTester(runs);
            runModule(readFileSync(testPath, 'utf8'), testPath, function(name) {
                if(typeof name !== 'string') return {};
                // Required both as the module itself and as its named export, so the class carries itself
                if(name.includes('rule-tester')) return Object.assign(RuleTester, { RuleTester });
                if(name.includes('lib/rules/')) return {};
                if(name.endsWith('_utils')) return { unIndent };
                // A fixture parser stands in for the parser it names, so its rows are skipped as a custom parser
                if(name.includes('fixtures/parsers') || name.includes('fixture-parser'))
                    return () => ({ fixtureParser: true });
                if(name === '@typescript-eslint/parser') return typeScriptParser;
                if(name === 'globals') return globals;
                if(name === 'eslint-scope') return eslintRequire('eslint-scope');
                if(name.startsWith('node:') || ['assert', 'fs', 'path'].includes(name)) return eslintRequire(name);
                throw new Error(`${ruleName}.js requires ${name}, which this tool does not provide`);
            });
            return runs;
        },
        // Every run's rows, as written, in order
        rows(ruleName, runs) {
            return runs.flatMap(({ base, tests }) =>
                ['valid', 'invalid'].flatMap((kind) =>
                    (tests[kind] ?? []).map((item) => ({
                        row: typeof item === 'string' ? { code: item } : item,
                        base,
                    })),
                ),
            );
        },
        linterInput(ruleName, row, base) {
            const languageOptions = { ...(base.languageOptions ?? {}), ...(row.languageOptions ?? {}) };
            if(languageOptions.parser && languageOptions.parser !== typeScriptParser) {
                return { skipped: 'a custom parser' };
            }
            // As ESLint's RuleTester serves it, under rule-to-test, so a row's directive naming
            // rule-to-test/<rule> silences it and one naming the core rule configures another instance
            const ruleId = `rule-to-test/${ruleName}`;
            const rowGlobals = languageOptions.globals ?? {};
            const isBrowser = browserNames.every((name) => name in rowGlobals);
            return {
                filename: 'Case.ts',
                sourceType: languageOptions.sourceType ?? 'module',
                configuration: {
                    files: ['**/*.ts'],
                    plugins: { 'rule-to-test': { rules: { [ruleName]: builtinRules.get(ruleName) } } },
                    languageOptions: {
                        ecmaVersion: 'latest',
                        globals: rowGlobals,
                        parser: typeScriptParser,
                        parserOptions: languageOptions.parserOptions ?? {},
                        sourceType: languageOptions.sourceType ?? 'module',
                    },
                    // A row's directive that suppresses nothing is no verdict of the rule, so it is not reported
                    linterOptions: { reportUnusedDisableDirectives: 'off' },
                    rules: { [ruleId]: ['error', ...(row.options ?? [])] },
                },
                ruleId,
                usesGlobals: isBrowser
                    ? Object.entries(rowGlobals).some(([name, access]) => globals.browser[name] !== access)
                    : Boolean(row.languageOptions?.globals || base.languageOptions?.globals),
                environment: isBrowser ? 'browser' : undefined,
            };
        },
    };
}

// The core rule a plugin's test file runs instead of its own, named, or undefined for a run of its own rule.
// A run's name alone does not say, since several files run their own rule under another name.
function coreRuleRun(name, rule) {
    return rule !== undefined && builtinRules.get(name) === rule ? name : undefined;
}

// The shared shape of a plugin row's ESLint input: the plugin loaded, the row's rule on, and its settings
function pluginConfiguration(plugins, ruleId, row, languageOptions, settings) {
    return {
        // A pattern a file of every extension the families run matches, since `**/*` alone matches none
        files: ['**/*.ts', '**/*.tsx', '**/*.mts', '**/*.cts', '**/*.js', '**/*.jsx', '**/*.mjs', '**/*.cjs'],
        plugins,
        languageOptions,
        settings: settings ?? {},
        linterOptions: { reportUnusedDisableDirectives: 'off' },
        rules: { [ruleId]: ['error', ...(row.options ?? [])] },
    };
}

// The parser options a row sets beyond what every row of the family is run with, recorded so a row whose
// verdict leans on one is visible as such
function extraParserOptions(parserOptions, ordinary) {
    const extra = {};
    for(const [key, value] of Object.entries(parserOptions ?? {})) {
        if(ordinary.includes(key)) continue;
        if(key === 'ecmaFeatures') {
            const features = Object.fromEntries(Object.entries(value ?? {}).filter(([feature]) => feature !== 'jsx'));
            if(Object.keys(features).length > 0) extra.ecmaFeatures = features;
            continue;
        }
        extra[key] = value;
    }
    return Object.keys(extra).length > 0 ? extra : undefined;
}

// eslint-plugin-react, whose tests expand each row across parsers through tests/helpers/parsers.js
function reactFamily() {
    const pluginDirectory = realpathSync(NodePath.dirname(homeRequire.resolve('eslint-plugin-react/package.json')));
    const version = homeRequire('eslint-plugin-react/package.json').version;
    const plugin = homeRequire('eslint-plugin-react');
    const rulesDirectory = NodePath.join(
        argumentValues.cache,
        `eslint-plugin-react-${version}`,
        'tests',
        'lib',
        'rules',
    );
    if(!existsSync(rulesDirectory)) {
        fetchArchive('jsx-eslint/eslint-plugin-react', `refs/tags/v${version}`, `eslint-plugin-react-${version}`, [
            'tests',
        ]);
    }
    const parserNames = {
        BABEL_ESLINT: 'babel-eslint',
        '@BABEL_ESLINT': '@babel/eslint-parser',
        TYPESCRIPT_ESLINT: 'typescript-eslint-parser',
        '@TYPESCRIPT_ESLINT': '@typescript-eslint/parser',
    };
    // tests/helpers/parsers.js, reduced to what decides a row's fate: whether upstream runs it under
    // @typescript-eslint/parser at all, which is the run this corpus records
    const parsers = {
        ...Object.fromEntries(Object.entries(parserNames).map(([constant, name]) => [constant, `parser:${name}`])),
        disableNewTS: (test) => ({ ...test, features: [].concat(test.features ?? [], 'no-ts-new') }),
        skipDueToMultiErrorSorting: false,
        babelParserOptions: (test) => test.parserOptions,
        all(tests) {
            return tests.map(function(test) {
                if(typeof test === 'string') test = { code: test };
                if('parser' in test) return test;
                const features = new Set([].concat(test.features ?? []));
                const { features: _features, ...row } = test;
                const skipTS =
                    features.has('no-ts') ||
                    features.has('flow') ||
                    features.has('jsx namespace') ||
                    features.has('bind operator') ||
                    features.has('do expressions');
                if(skipTS || features.has('no-ts-new')) {
                    return {
                        ...row,
                        corpusSkipped: `upstream runs it under no @typescript-eslint/parser (features: ${[...features].join(', ')})`,
                    };
                }
                return row;
            });
        },
    };
    return {
        version,
        prefix: 'react/',
        defaultFilename: 'Case.tsx',
        testFiles: (ruleName) => [NodePath.join(rulesDirectory, `${ruleName}.js`)].filter(existsSync),
        meta: (ruleName) => plugin.rules[ruleName]?.meta,
        recordedRuns(ruleName, testPath) {
            const runs = [];
            const RuleTester = recordingRuleTester(runs);
            const definers = new Map();
            const shimmedRequire = function(name) {
                if(name === '../../helpers/ruleTester') return RuleTester;
                if(name === '../../helpers/parsers') return parsers;
                // A helper rule a test defines beside the one it runs, which the plugin loaded in full already has
                if(name === '../../helpers/getRuleDefiner') {
                    return (tester) => definers.get(tester) ?? definers.set(tester, { defineRule() {} }).get(tester);
                }
                if(name === '../../helpers/getESLintCoreRule') return (ruleId) => builtinRules.get(ruleId);
                if(name.startsWith('../../../lib/rules/')) return plugin.rules[NodePath.basename(name)] ?? {};
                if(name === 'eslint/package.json') return eslintRequire('./package.json');
                // Loaded for its side effect alone, and its rows are skipped as another parser's
                if(name === 'babel-eslint') return {};
                // Read to find the installed JSX parser's version, which decides which rows exist
                if(name === 'resolve') return { sync: (request) => eslintRequire.resolve(request) };
                if(NodePath.isAbsolute(name)) return eslintRequire(name);
                if(name === '@typescript-eslint/parser/package.json') return homeRequire(name);
                // Versions of parsers this corpus does not run, read only to choose which of their rows exist
                if(name === 'babel-eslint/package.json') return { version: '10.1.0' };
                if(name === '@babel/eslint-parser/package.json') return { version: '7.25.0' };
                if(name === 'semver' || name === 'object.entries' || name === 'array.prototype.flatmap')
                    return createRequire(NodePath.join(pluginDirectory, 'package.json'))(name);
                if(name.startsWith('node:') || ['assert', 'fs', 'path'].includes(name)) return eslintRequire(name);
                throw new Error(`${ruleName}.js requires ${name}, which this tool does not provide`);
            };
            shimmedRequire.resolve = (request) => eslintRequire.resolve(request);
            runModule(readFileSync(testPath, 'utf8'), testPath, shimmedRequire);
            return runs;
        },
        rows(ruleName, runs) {
            return runs.flatMap(({ name, rule, base, tests }) =>
                ['valid', 'invalid'].flatMap((kind) =>
                    (tests[kind] ?? []).map((item) => ({
                        row: typeof item === 'string' ? { code: item } : item,
                        base,
                        // jsx-uses-vars and its kin are tested through the core rule they mark uses for
                        runRule: coreRuleRun(name, rule),
                    })),
                ),
            );
        },
        linterInput(ruleName, row, base, runRule) {
            if(row.corpusSkipped) return { skipped: row.corpusSkipped };
            const parser = row.parser ?? base.parser;
            if(parser && parser !== parsers['@TYPESCRIPT_ESLINT']) {
                const parserName = parser.replace(/^parser:/u, '');
                return { skipped: `upstream runs it under ${parserName} alone` };
            }
            const parserOptions = deepMerge(base.parserOptions ?? {}, row.parserOptions ?? {});
            const settings = deepMerge(base.settings, row.settings);
            const globals = { ...(base.globals ?? {}), ...(row.globals ?? {}) };
            const ruleId = runRule ?? `react/${ruleName}`;
            return {
                filename: row.filename ?? 'Case.tsx',
                configuration: pluginConfiguration(
                    { react: plugin },
                    ruleId,
                    row,
                    {
                        ecmaVersion: 'latest',
                        sourceType: 'module',
                        globals,
                        parser: typeScriptParser,
                        parserOptions: { ...parserOptions, ecmaFeatures: { ...parserOptions.ecmaFeatures, jsx: true } },
                    },
                    settings,
                ),
                ruleId,
                usesGlobals: Object.keys(globals).length > 0,
                settings,
                sourceType: parserOptions.sourceType,
                parserOptions: extraParserOptions(parserOptions, ['ecmaVersion', 'sourceType']),
            };
        },
    };
}

// eslint-plugin-react-hooks, whose tests live in React's repository and run each row under several parsers
function reactHooksFamily() {
    const version = homeRequire('eslint-plugin-react-hooks/package.json').version;
    const plugin = homeRequire('eslint-plugin-react-hooks').default ?? homeRequire('eslint-plugin-react-hooks');
    // The commit the published package was built from, which the plugin's own versions are not tagged at
    const commits = { '7.1.1': '1ddff43c41147b880c22eb363e07aade5a71c5d9' };
    if(!commits[version]) throw new Error(`name the React commit eslint-plugin-react-hooks ${version} was built from`);
    const testsDirectory = NodePath.join(argumentValues.cache, `react-hooks-${version}`, '__tests__');
    const files = {
        'rules-of-hooks': ['ESLintRulesOfHooks-test.js'],
        'exhaustive-deps': ['ESLintRuleExhaustiveDeps-test.js'],
        immutability: ['ReactCompilerRuleTypescript-test.ts', 'ReactCompilerRuleFlow-test.ts'],
    };
    if(!existsSync(testsDirectory)) {
        mkdirSync(testsDirectory, { recursive: true });
        for(const file of Object.values(files).flat()) {
            execFileSync('curl', [
                '-sSfL',
                '-o',
                NodePath.join(testsDirectory, file),
                `https://raw.githubusercontent.com/facebook/react/${commits[version]}/packages/eslint-plugin-react-hooks/__tests__/${file}`,
            ]);
        }
    }
    const typeScript = homeRequire('typescript');
    return {
        version,
        prefix: 'react-hooks/',
        defaultFilename: 'Case.tsx',
        testFiles: (ruleName) => (files[ruleName] ?? []).map((file) => NodePath.join(testsDirectory, file)),
        meta: (ruleName) => plugin.rules[ruleName]?.meta,
        recordedRuns(ruleName, testPath) {
            const runs = [];
            const RuleTester = recordingRuleTester(runs);
            const shimmedRequire = function(name) {
                if(['eslint', 'eslint-v7', 'eslint-v8', 'eslint-v9'].includes(name)) return { RuleTester };
                if(name === 'eslint-plugin-react-hooks') return { default: plugin };
                if(name === '../src/shared/ReactCompiler') {
                    return { allRules: new Proxy({}, { get: (_target, rule) => ({ rule: plugin.rules[rule] }) }) };
                }
                // A parser stands for itself by name, so a run says which parser upstream gave it
                return { corpusParser: name };
            };
            shimmedRequire.resolve = (name) => `parser:${name}`;
            let text = readFileSync(testPath, 'utf8');
            if(testPath.endsWith('.ts')) {
                text = typeScript.transpileModule(text, {
                    compilerOptions: { module: typeScript.ModuleKind.CommonJS, target: typeScript.ScriptTarget.ES2022 },
                }).outputText;
            }
            // Upstream drops its rows marked skip unless CI is set, and a dropped row would read as one that agreed
            const continuousIntegration = process.env.CI;
            process.env.CI = '1';
            try {
                runModule(text, testPath, shimmedRequire, testFramework);
            }
            finally {
                if(continuousIntegration === undefined) delete process.env.CI;
                else process.env.CI = continuousIntegration;
            }
            return runs;
        },
        // Each distinct row once, in the order first seen, replayed when some run of it is under a
        // @typescript-eslint/parser and skipped naming the parsers upstream gives it otherwise
        rows(_ruleName, runs) {
            const parserOf = (base) => {
                const parser = base.languageOptions?.parser ?? base.parser;
                const name = typeof parser === 'string' ? parser.replace(/^parser:/u, '') : parser?.corpusParser;
                return name ?? 'espree';
            };
            const distinct = new Map();
            for(const { base, tests } of runs) {
                for(const kind of ['valid', 'invalid']) {
                    for(const item of tests[kind] ?? []) {
                        const row = typeof item === 'string' ? { code: item } : item;
                        const identity = JSON.stringify([
                            row.code,
                            row.options ?? null,
                            row.filename ?? null,
                            row.settings ?? null,
                        ]);
                        if(!distinct.has(identity)) distinct.set(identity, { row, parsers: new Map() });
                        distinct.get(identity).parsers.set(parserOf(base), base);
                    }
                }
            }
            return [...distinct.values()].map(function({ row, parsers }) {
                const typeScriptRun = [...parsers.keys()].find((name) => name.startsWith('@typescript-eslint/parser'));
                if(typeScriptRun) return { row, base: parsers.get(typeScriptRun) };
                return {
                    row: { ...row, corpusSkipped: `upstream runs it only under ${[...parsers.keys()].join(', ')}` },
                    base: {},
                };
            });
        },
        linterInput(ruleName, row, base) {
            if(row.corpusSkipped) return { skipped: row.corpusSkipped };
            if(row.skip) return { skipped: 'upstream skips it' };
            const baseLanguage = base.languageOptions ?? {};
            const parserOptions = deepMerge(
                deepMerge(base.parserOptions ?? {}, baseLanguage.parserOptions ?? {}),
                deepMerge(row.parserOptions ?? {}, row.languageOptions?.parserOptions ?? {}),
            );
            const ruleId = `react-hooks/${ruleName}`;
            return {
                filename: row.filename ?? 'Case.tsx',
                configuration: pluginConfiguration(
                    { 'react-hooks': plugin },
                    ruleId,
                    row,
                    {
                        ecmaVersion: 'latest',
                        sourceType: 'module',
                        parser: typeScriptParser,
                        parserOptions: { ...parserOptions, ecmaFeatures: { ...parserOptions.ecmaFeatures, jsx: true } },
                    },
                    row.settings,
                ),
                ruleId,
                settings: row.settings,
                sourceType: parserOptions.sourceType,
                parserOptions: extraParserOptions(parserOptions, ['ecmaVersion', 'sourceType']),
            };
        },
    };
}

// The helper rules typescript-eslint's tests define that change the rule under test's verdict: use-every-a marks
// every `a` used
const verdictHelperRules = new Set(['use-every-a']);

// Rules whose rows lean on `console`, which upstream's fixtures take from @types/node and the vendored ones,
// whose types are empty, do not have. Untyped, `console.log()` is an error type rather than void, and ESLint
// said nothing on 55 of the 57 rows no-confusing-void-expression's authors call invalid. The DOM library
// declares it as well, and upstream vendors a project with that library, which both linters can build.
const consoleRules = new Set(['no-confusing-void-expression']);
const consoleProject = './tsconfig.lib-dom.json';

// typescript-eslint, whose tests are TypeScript run by its own RuleTester against a fixtures directory
function typeScriptEslintFamily() {
    const pluginPackageDirectory = realpathSync(
        NodePath.dirname(homeRequire.resolve('@typescript-eslint/eslint-plugin/package.json')),
    );
    const version = homeRequire('@typescript-eslint/eslint-plugin/package.json').version;
    const plugin = homeRequire('@typescript-eslint/eslint-plugin');
    const pluginRequire = createRequire(NodePath.join(pluginPackageDirectory, 'package.json'));
    const typeScript = homeRequire('typescript');
    const semver = homeRequire('semver');
    const testsVersion = argumentValues['tests-version'] ?? version;
    const testsDirectory = NodePath.join(
        argumentValues.cache,
        `typescript-eslint-${testsVersion}`,
        'packages',
        'eslint-plugin',
        'tests',
    );
    if(!existsSync(testsDirectory)) {
        fetchArchive(
            'typescript-eslint/typescript-eslint',
            `refs/tags/v${testsVersion}`,
            `typescript-eslint-${testsVersion}`,
            ['packages/eslint-plugin/tests'],
        );
    }

    // The fixtures are vendored beside the rows, and the rows are run against the vendored copy, so the
    // program ESLint builds is the one cohere's replay builds. Their tsconfigs name the node and react
    // type packages, which a cohere fixture program cannot resolve, so both are dropped from types here
    // and both linters see the same program: a row that leaned on @types/node reads the same in each.
    const fixturesDirectory = NodePath.resolve(argumentValues.out, 'fixtures');
    mkdirSync(fixturesDirectory, { recursive: true });
    cpSync(NodePath.join(testsDirectory, 'fixtures'), fixturesDirectory, { recursive: true });
    for(const entry of readdirSync(fixturesDirectory, { recursive: true })) {
        const path = NodePath.join(fixturesDirectory, entry);
        if(!entry.endsWith('.json')) continue;
        const text = readFileSync(path, 'utf8');
        const rewritten = text.replace(/"types": \["node", "react"\]/u, '"types": []');
        if(rewritten !== text) writeFileSync(path, rewritten);
    }
    // cohere's fixture program resolves nothing outside its files, so ESLint's must not either: a
    // node_modules above the fixtures gave ESLint React's types, and three rows a verdict cohere's
    // program cannot reach. The corpus is extracted only where no directory above it has one.
    for(
        let directory = fixturesDirectory;
        NodePath.dirname(directory) !== directory;
        directory = NodePath.dirname(directory)
    ) {
        if(existsSync(NodePath.join(directory, 'node_modules'))) {
            throw new Error(`${directory} holds node_modules, which the fixture program would resolve modules from`);
        }
    }
    // Upstream's tests name some fixtures by their path from the working directory, which is the fixture
    // project's root here, so a row's options hold the same path on every machine
    process.chdir(fixturesDirectory);

    const noFormat = (strings, ...values) => String.raw({ raw: strings.raw ?? strings }, ...values);

    // Each test file, and each test helper it imports, transpiled and loaded once per rule
    function loader(runs) {
        const RuleTester = recordingRuleTester(runs);
        const modules = new Map();
        const load = function(path) {
            if(modules.has(path)) return modules.get(path);
            // A cycle back to this file while it loads reads an empty module, as CommonJS would
            modules.set(path, {});
            const output = typeScript.transpileModule(readFileSync(path, 'utf8'), {
                fileName: path,
                compilerOptions: {
                    module: typeScript.ModuleKind.CommonJS,
                    target: typeScript.ScriptTarget.ES2022,
                    esModuleInterop: true,
                },
            }).outputText;
            // vitest's globals are on, so a test file may call describe and it without importing them
            const loaded = runModule(output, path, (name) => resolve(name, path), testFramework);
            modules.set(path, loaded);
            return loaded;
        };
        const resolve = function(name, from) {
            if(name === '@typescript-eslint/rule-tester') return { RuleTester, noFormat };
            if(name === 'vitest') return { ...testFramework, vi: {} };
            if(/(^|\/)RuleTester$/u.test(name)) {
                return {
                    getFixturesRootDir: () => fixturesDirectory,
                    createRuleTesterWithTypes(provided = {}) {
                        const parserOptions = {
                            ...provided,
                            tsconfigRootDir: provided.tsconfigRootDir ?? fixturesDirectory,
                        };
                        parserOptions.projectService ??= !parserOptions.project;
                        return new RuleTester({ languageOptions: { parserOptions } });
                    },
                };
            }
            if(name.startsWith('.')) {
                const target = NodePath.resolve(NodePath.dirname(from), name);
                // The plugin's own source, read from its published build
                const source = NodePath.join(testsDirectory, '..', 'src');
                if(target.startsWith(source + NodePath.sep)) {
                    return pluginRequire(
                        NodePath.join(pluginPackageDirectory, 'dist', NodePath.relative(source, target)),
                    );
                }
                for(const candidate of [target + '.ts', target + '.tsx', NodePath.join(target, 'index.ts')]) {
                    if(existsSync(candidate)) return load(candidate);
                }
                throw new Error(`${NodePath.basename(from)} requires ${name}, which is not in the tests`);
            }
            if(name.startsWith('node:') || ['assert', 'fs', 'path'].includes(name)) return eslintRequire(name);
            if(name.startsWith('@typescript-eslint/') || name === 'typescript') return pluginRequire(name);
            // A package a test helper reads, as the plugin or ESLint resolves it: ajv, for one
            for(const requireFrom of [pluginRequire, homeRequire, eslintRequire]) {
                try {
                    return requireFrom(name);
                }
                catch {
                    // Not resolvable from there, so the next is asked
                }
            }
            throw new Error(`${NodePath.basename(from)} requires ${name}, which this tool does not provide`);
        };
        return load;
    }

    const satisfiesConstraints = (constraints) =>
        Object.entries(constraints ?? {}).every(function([packageName, constraint]) {
            const range = typeof constraint === 'string' ? { range: `>=${constraint}` } : constraint;
            const installed = homeRequire(`${packageName}/package.json`).version;
            return semver.satisfies(installed, range.range, { includePrerelease: true, ...range.options });
        });

    return {
        version,
        prefix: '@typescript-eslint/',
        defaultFilename: 'file.ts',
        testFiles(ruleName) {
            const single = NodePath.join(testsDirectory, 'rules', `${ruleName}.test.ts`);
            if(existsSync(single)) return [single];
            const directory = NodePath.join(testsDirectory, 'rules', ruleName);
            if(!existsSync(directory)) return [];
            return readdirSync(directory, { recursive: true })
                .filter((entry) => entry.endsWith('.test.ts'))
                .sort()
                .map((entry) => NodePath.join(directory, entry));
        },
        meta: (ruleName) => plugin.rules[ruleName]?.meta,
        recordedRuns(_ruleName, testPath) {
            const runs = [];
            loader(runs)(testPath);
            return runs;
        },
        rows(ruleName, runs) {
            return runs.flatMap(({ name, rule, base, definedRules, tests }) =>
                ['valid', 'invalid'].flatMap((kind) =>
                    (tests[kind] ?? []).map((item) => ({
                        row: typeof item === 'string' ? { code: item } : item,
                        base: { ...base, definedRules },
                        runRule: coreRuleRun(name, rule),
                    })),
                ),
            );
        },
        linterInput(ruleName, row, base, runRule) {
            if(row.skip) return { skipped: 'upstream skips it' };
            if(!satisfiesConstraints(row.dependencyConstraints)) {
                return { skipped: `upstream skips it here: ${JSON.stringify(row.dependencyConstraints)}` };
            }
            const baseLanguage = base.languageOptions ?? {};
            const rowLanguage = row.languageOptions ?? {};
            const parser = rowLanguage.parser ?? baseLanguage.parser;
            if(parser && parser !== typeScriptParser) return { skipped: 'a custom parser' };
            // A rule the test defines beside its own that changes the verdict, which a row turns on with an inline
            // comment. cohere has no counterpart for a tester's helper rule. collect-unused-vars only runs the
            // analysis early and changes nothing, so its row replays.
            const helperRule = Object.keys(base.definedRules ?? {}).find(
                (name) => verdictHelperRules.has(name) && row.code.includes(`@rule-tester/${name}`),
            );
            if(helperRule) return { skipped: `it turns on the tester's helper rule @rule-tester/${helperRule}` };
            const parserOptions = deepMerge(baseLanguage.parserOptions ?? {}, rowLanguage.parserOptions ?? {});
            // A row that names its own project keeps it
            if(consoleRules.has(ruleName) && !parserOptions.project) {
                parserOptions.project = consoleProject;
                parserOptions.projectService = false;
            }
            const typed = Boolean(parserOptions.project || parserOptions.projectService);
            const rootDirectory = parserOptions.tsconfigRootDir ?? fixturesDirectory;
            const filename = row.filename ?? (parserOptions.ecmaFeatures?.jsx ? 'react.tsx' : 'file.ts');
            const absolute = NodePath.resolve(rootDirectory, filename);
            const relative = NodePath.relative(fixturesDirectory, absolute);
            if(relative.startsWith('..')) return { skipped: `a file outside the fixtures: ${filename}` };
            // The tsconfig a typed row is built with: the project it names, or the project service's nearest one
            const tsconfig =
                parserOptions.project && typeof parserOptions.project === 'string'
                    ? NodePath.relative(fixturesDirectory, NodePath.resolve(rootDirectory, parserOptions.project))
                    : NodePath.relative(fixturesDirectory, NodePath.join(rootDirectory, 'tsconfig.json'));
            const globals = { ...(baseLanguage.globals ?? {}), ...(rowLanguage.globals ?? {}) };
            const settings = deepMerge(base.settings, row.settings);
            // As typescript-eslint's tester serves it: the rule under test and any a test defines, under
            // @rule-tester, which is the name a row's inline comment configures them by
            const ruleId = runRule ?? `@rule-tester/${ruleName}`;
            return {
                filename: typed ? absolute : filename,
                recordedFilename: relative,
                tsconfig,
                linterDirectory: typed ? rootDirectory : undefined,
                configuration: pluginConfiguration(
                    {
                        '@rule-tester': { rules: { [ruleName]: plugin.rules[ruleName], ...base.definedRules } },
                        '@typescript-eslint': plugin,
                    },
                    ruleId,
                    row,
                    {
                        ecmaVersion: 'latest',
                        sourceType: 'module',
                        globals,
                        parser: typeScriptParser,
                        parserOptions: { disallowAutomaticSingleRunInference: true, ...parserOptions },
                    },
                    settings,
                ),
                ruleId,
                usesGlobals: Object.keys(globals).length > 0,
                settings,
                sourceType: parserOptions.sourceType ?? rowLanguage.sourceType ?? baseLanguage.sourceType,
                parserOptions: extraParserOptions(parserOptions, [
                    'ecmaVersion',
                    'sourceType',
                    'project',
                    'projectService',
                    'tsconfigRootDir',
                    'disallowAutomaticSingleRunInference',
                ]),
            };
        },
    };
}

// Rules whose tests run every row once per mode, a mode being the values of the parser options named, and
// which are written once per row with a verdict per mode rather than once per mode (#1mcvp3r, as
// system_cohere ruled for no-empty-function's matrix): consistent-type-imports runs its 121 rows under three
// combinations of experimentalDecorators and emitDecoratorMetadata, which as rows were 116 KB.
const matrixRules = {
    'typescript-eslint': { 'consistent-type-imports': ['emitDecoratorMetadata', 'experimentalDecorators'] },
};

// A rule's rows as modes, a matrix and the rows outside it. The matrix is the leading blocks of rows, one
// block per mode, each holding the same rows in the same order under its own mode; each matrix row is
// written once with its verdict under every mode, and its parser options without the mode's. The test
// expands it back, mode by mode, into exactly the rows it stands for. A rule whose rows lack that shape
// stops the extract, since a matrix that did not expand to the rows would be a record of other rows.
function matrixText(ruleName, rows, modeKeys) {
    const split = function(row) {
        const { parserOptions = {}, eslint, output, suggestions, skipped, ...identity } = row;
        const mode = {};
        const extra = {};
        for(const [key, value] of Object.entries(parserOptions)) (modeKeys.includes(key) ? mode : extra)[key] = value;
        if(Object.keys(extra).length > 0) identity.parserOptions = extra;
        const verdict =
            skipped !== undefined
                ? { skipped }
                : {
                      eslint,
                      ...(output !== undefined ? { output } : {}),
                      ...(suggestions !== undefined ? { suggestions } : {}),
                  };
        return { mode: asciiJson(mode), identity: asciiJson(identity), verdict };
    };
    const parts = rows.map(split);
    const blockLength = parts.findIndex((part) => part.mode !== parts[0].mode);
    const blocks = [];
    for(let start = 0; blockLength > 0 && start + blockLength <= parts.length; start += blockLength) {
        const block = parts.slice(start, start + blockLength);
        const sameRows = block.every((part, index) => part.identity === parts[index].identity);
        const oneMode = block.every((part) => part.mode === block[0].mode);
        if(!sameRows || !oneMode || blocks.some((earlier) => earlier[0].mode === block[0].mode)) break;
        blocks.push(block);
    }
    if(blocks.length < 2) throw new Error(`${ruleName}'s rows do not repeat under modes of ${modeKeys.join(', ')}`);
    const matrixRows = blocks[0].map(function(part, index) {
        return asciiJson({ ...JSON.parse(part.identity), verdicts: blocks.map((block) => block[index].verdict) });
    });
    const rest = rows.slice(blocks.length * blockLength).map(asciiJson);
    return (
        `{"modes":[${blocks.map((block) => block[0].mode).join(',')}],\n"matrix":[\n` +
        matrixRows.join(',\n') +
        '\n],\n"rows":[\n' +
        rest.join(',\n') +
        '\n]}\n'
    );
}

// The core rules cohere registers are the ones with no plugin prefix; a plugin's, the ones with its prefix
const ruleNames = execFileSync(argumentValues.cohere, ['--rules'], { encoding: 'utf8' })
    .split('\n')
    .filter((name) =>
        familyDefinition.prefix === ''
            ? name !== '' && !name.includes('/')
            : name.startsWith(familyDefinition.prefix) && !name.slice(familyDefinition.prefix.length).includes('/'),
    )
    .map((name) => name.slice(familyDefinition.prefix.length));
if(ruleNames.length === 0) {
    // `cohere --rules` answers for the project it is run from, so one of another language has none of these
    throw new Error(`cohere --rules names no rule of ${family} from ${process.cwd()}: run this from another directory`);
}

// The authority's verdict on one row, as each finding's message id and source range, the row's source
// after one pass of its fixes, and each finding's suggestions
function eslintVerdict(input, row) {
    let messages;
    try {
        messages = new Linter({ configType: 'flat', cwd: input.linterDirectory }).verify(
            row.code,
            [input.configuration],
            {
                filename: input.filename,
            },
        );
    }
    catch(error) {
        return { skipped: `ESLint threw: ${String(error.message).split('\n')[0]}` };
    }
    // A message no rule owns is ESLint refusing the row: a parse failure, or a file no configuration matches.
    // Every family turns unused disable directives off, since that message is no rule's either: with it on,
    // two of no-inline-comments' rows read as unparsed.
    const fatal = messages.find((message) => !message.ruleId);
    if(fatal) return { skipped: `no parse under the TypeScript parser: ${fatal.message}` };

    // Lines as ESLint counts them, which ends one at \r, \u2028 and \u2029 as well as \n
    const lineStarts = [0];
    for(const lineBreak of row.code.matchAll(/\r\n|[\r\n\u2028\u2029]/gu))
        lineStarts.push(lineBreak.index + lineBreak[0].length);
    const offsetOf = (line, column) => lineStarts[line - 1] + column - 1;
    // Only the row's own rule. A row may turn another rule on with an inline `/*eslint ...*/` comment,
    // or name one ESLint cannot find, and either puts that rule's messages beside this one's: three of
    // prefer-const's rows recorded no-undef-init's finding and a missing-definition error as its own.
    const ruleMessages = messages.filter((message) => message.ruleId === input.ruleId);
    return {
        findings: ruleMessages.map(function(message) {
            const start = offsetOf(message.line, message.column);
            const end = message.endLine ? offsetOf(message.endLine, message.endColumn) : start;
            return {
                messageId: message.messageId ?? null,
                start,
                end,
                text: row.code.slice(start, end),
                // Each applied alone, as RuleTester applies a suggestion to assert its output
                suggestions: (message.suggestions ?? []).map((suggestion) => ({
                    ...(suggestion.messageId ? { messageId: suggestion.messageId } : { desc: suggestion.desc }),
                    output: SourceCodeFixer.applyFixes(row.code, [suggestion]).output,
                })),
            };
        }),
        // One pass of the rule's own fixes, as RuleTester computes the output it asserts, or null for none
        output: ruleMessages.some((message) => message.fix)
            ? SourceCodeFixer.applyFixes(row.code, ruleMessages).output
            : null,
    };
}

mkdirSync(argumentValues.out, { recursive: true });
const summary = {
    family,
    version: familyDefinition.version,
    eslintVersion,
    rules: 0,
    rows: 0,
    replayed: 0,
    skipped: 0,
    skippedFor: {},
    withoutTests: [],
    mostlySilent: [],
    unreadable: [],
};
for(const ruleName of ruleNames) {
    if(argumentValues.rule && ruleName !== argumentValues.rule) continue;
    const testFiles = familyDefinition.testFiles(ruleName);
    if(testFiles.length === 0) {
        if(family === 'core') summary.unreadable.push(`${ruleName}: ESLint ${eslintVersion} has no test file for it`);
        else summary.withoutTests.push(ruleName);
        continue;
    }
    let runs;
    try {
        runs = testFiles.flatMap((testFile) => familyDefinition.recordedRuns(ruleName, testFile));
    }
    catch(error) {
        summary.unreadable.push(`${ruleName}: ${error.message}`);
        continue;
    }
    // One row per line, so a re-extract reads as a diff of the rows that changed
    const vendoredRows = [];
    const invalidRows = [];
    const fixable = Boolean(familyDefinition.meta(ruleName)?.fixable);
    for(const { row, base, runRule } of familyDefinition.rows(ruleName, runs)) {
        if(row.code.length > largestVendoredRow) {
            const key = rowKey(row.code, row.options);
            if(!runElsewhere.has(key)) {
                throw new Error(
                    `${ruleName} has a row of ${row.code.length} characters, key ${key}, ` +
                        'and runElsewhere names no test that runs it',
                );
            }
            vendoredRows.push({ code: row.code.slice(0, 32), key, skipped: runElsewhere.get(key) });
            summary.skipped += 1;
            continue;
        }
        const input = familyDefinition.linterInput(ruleName, row, base, runRule);
        const verdict = input.skipped ? input : eslintVerdict(input, row);
        const vendored = { code: row.code };
        if(runRule && family !== 'core') vendored.rule = runRule;
        if(row.options?.length) vendored.options = row.options;
        const filename = input.recordedFilename ?? input.filename;
        if(family !== 'core' && filename && filename !== familyDefinition.defaultFilename) vendored.filename = filename;
        if(input.tsconfig && input.tsconfig !== 'tsconfig.json') vendored.tsconfig = input.tsconfig;
        if(input.settings && Object.keys(input.settings).length > 0) vendored.settings = input.settings;
        // The source type the parser analyzes the row as, where it is not a module: a script declares its
        // top-level names in the global scope, so the same code can answer differently as each
        if(input.sourceType && input.sourceType !== 'module') vendored.sourceType = input.sourceType;
        if(input.parserOptions) vendored.parserOptions = input.parserOptions;
        if(input.usesGlobals) vendored.usesGlobals = true;
        if(input.environment) vendored.environment = input.environment;
        if(verdict.skipped) {
            vendored.skipped = verdict.skipped;
            summary.skipped += 1;
            const reason = verdict.skipped.replace(/:.*$/su, '').slice(0, 80);
            summary.skippedFor[reason] = (summary.skippedFor[reason] ?? 0) + 1;
        }
        else {
            vendored.eslint = verdict.findings.map((finding) => [finding.messageId, finding.start, finding.end]);
            if(fixable && verdict.findings.length > 0) vendored.output = verdict.output;
            if(verdict.findings.some((finding) => finding.suggestions.length > 0)) {
                vendored.suggestions = verdict.findings.map((finding) => finding.suggestions);
            }
            // A test's `errors` is its list of findings, or how many there are
            if(row.errors?.length > 0 || row.errors > 0) invalidRows.push(vendored);
            summary.replayed += 1;
        }
        vendoredRows.push(vendored);
    }
    // A row ESLint's own test calls invalid and ESLint says nothing on leans on something the replay leaves
    // out, a package's types for one. When most of a rule's do, the recording lacks what the rule looks for,
    // and a port that never reported would agree with it, so the rule is not written.
    const silent = invalidRows.filter((row) => row.eslint.length === 0).length;
    if(silent > invalidRows.length / 2) {
        summary.mostlySilent.push(`${ruleName}: silent on ${silent} of its ${invalidRows.length} invalid rows`);
        continue;
    }
    const modeKeys = matrixRules[family]?.[ruleName];
    writeFileSync(
        NodePath.join(argumentValues.out, `${ruleName}.json`),
        modeKeys
            ? matrixText(ruleName, vendoredRows, modeKeys)
            : '[\n' + vendoredRows.map(asciiJson).join(',\n') + '\n]\n',
    );
    summary.rules += 1;
    summary.rows += vendoredRows.length;
}
console.log(JSON.stringify(summary, null, 1));
if(summary.unreadable.length > 0 || summary.mostlySilent.length > 0) process.exitCode = 1;
