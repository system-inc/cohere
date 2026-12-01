/*
 * Ask the real Tailwind 4.3.3 candidate parser what it read for a corpus of class strings, and emit
 * the candidates as JSON.
 *
 * The Go port of `candidate.ts` is checked against these readings rather than against a reading of
 * the TypeScript source, for the reason generate_css_parser and generate_data_type exist: the
 * two are different claims. The one that decides this component is **order**. `parseCandidate` is a
 * generator, several classes yield more than one candidate, and the first that compiles wins. A
 * port that yields the same set in a different order gives a different final answer with nothing
 * anywhere reporting an error. `border-b` is the canonical case: `border-b` as an exact functional
 * root comes first, `border` with the named value `b` comes second. Swap them and every
 * `border-b` in the repository silently resolves to a different utility.
 *
 * So each case records the candidates as an ordered array, and `ambiguous` marks the ones where
 * that order is observable at all.
 *
 * # Why the design-system tables are captured too
 *
 * `parseCandidate` is not a pure function of its input. It asks the design system four questions:
 * `utilities.has(root, kind)`, `variants.has(root)`, `variants.kind(root)` and
 * `variants.compoundsWith(root, child)`. Those answers are what decide where a class splits, and
 * they come from this repository's `@theme` and `@utility` blocks as much as from the framework.
 *
 * Capturing the answers alongside the readings is what makes the Go test a test of the parser
 * rather than a test of a stubbed table someone hand-typed. The port is handed the same utility
 * and variant roots the engine had, so a disagreement is a parser defect and can be nothing else.
 *
 * # Why the public API, not a bundle probe
 *
 * generate_css_parser has to re-export the bundle's source and locate `parse` by behavior,
 * because `parse` is not exported. `parseCandidate` is different: `__unstable__loadDesignSystem` is
 * a real export and it returns an object carrying `parseCandidate` under that name, surviving
 * minification because it is a property rather than a binding. The identity check below still runs
 * — `border-b` must yield exactly the two-candidate reading described above — so a future Tailwind
 * that reshapes this fails loudly instead of quietly capturing something else.
 */

import * as NodeFileSystem from 'node:fs';
import * as NodePath from 'node:path';

/*
 * Empty positional slots are how the Go side passes "not supplied" for an earlier argument. The corpus is
 * a JSON array of class names main.go built with collapse.ReadingsCorpusPopulation, so the tree is read
 * by the one scan the readings oracle reads it by.
 */
const [, , packageRootArgument, corpusListRaw, themeEntryRaw] = process.argv;
const corpusListArgument = corpusListRaw || null;
const themeEntryArgument = themeEntryRaw || null;
if(!packageRootArgument) {
    process.stderr.write('usage: enumerate.mjs <tailwindcss package root> [corpus list json] [theme entry css]\n');
    process.exit(2);
}

const packageRoot = NodePath.resolve(packageRootArgument);
const packageJson = JSON.parse(NodeFileSystem.readFileSync(NodePath.join(packageRoot, 'package.json'), 'utf8'));

const { __unstable__loadDesignSystem } = await import(NodePath.join(packageRoot, 'dist', 'lib.mjs'));

/*
 * Load the design system. When a repository theme entry point is named, that file is the entry and
 * its `@import` graph is followed, so the tables carry this repository's own `@utility` blocks. The
 * exit criterion asks for the real repository, not for framework defaults.
 */
const themeEntry = themeEntryArgument ? NodePath.resolve(themeEntryArgument) : null;
const entrySource = themeEntry ? NodeFileSystem.readFileSync(themeEntry, 'utf8') : '@import "tailwindcss";';
const entryBase = themeEntry ? NodePath.dirname(themeEntry) : packageRoot;

async function loadStylesheet(id, base) {
    if(id === 'tailwindcss') {
        return {
            base: packageRoot,
            content: NodeFileSystem.readFileSync(NodePath.join(packageRoot, 'index.css'), 'utf8'),
        };
    }
    if(id.startsWith('tailwindcss/')) {
        const relative = id.slice('tailwindcss/'.length);
        for(const candidate of [relative, `${relative}.css`]) {
            const full = NodePath.join(packageRoot, candidate);
            if(NodeFileSystem.existsSync(full)) {
                return { base: NodePath.dirname(full), content: NodeFileSystem.readFileSync(full, 'utf8') };
            }
        }
    }
    const resolved = NodePath.resolve(base, id);
    for(const candidate of [resolved, `${resolved}.css`]) {
        if(NodeFileSystem.existsSync(candidate)) {
            return { base: NodePath.dirname(candidate), content: NodeFileSystem.readFileSync(candidate, 'utf8') };
        }
    }
    // A stylesheet the loader cannot find contributes nothing rather than aborting the capture; the
    // volume assertions at the end are what catch a graph that mostly failed to load.
    return { base, content: '' };
}

const designSystem = await __unstable__loadDesignSystem(entrySource, {
    base: entryBase,
    loadStylesheet,
    loadModule: async () => ({ base: entryBase, module: {} }),
});

/*
 * Identity check. `parseCandidate` must be the ambiguity-producing generator described at the top,
 * not something that merely returns an array of one.
 */
{
    const probe = [...designSystem.parseCandidate('border-b')];
    const shapedRight =
        probe.length === 2 &&
        probe[0].kind === 'functional' &&
        probe[0].root === 'border-b' &&
        probe[0].value === null &&
        probe[1].kind === 'functional' &&
        probe[1].root === 'border' &&
        probe[1].value?.kind === 'named' &&
        probe[1].value.value === 'b';
    if(!shapedRight) {
        process.stderr.write(
            'parseCandidate did not produce the known two-candidate reading for `border-b`; ' +
                'the export was located but is not the parser this fixture describes\n',
        );
        process.exit(3);
    }
}

/*
 * The design-system tables the parser consults, serialized so the Go test can answer the same four
 * questions the engine answered without reimplementing the theme.
 */
const utilityRoots = {};
for(const [root, entries] of designSystem.utilities.utilities) {
    utilityRoots[root] = [...new Set(entries.map((entry) => entry.kind))].sort();
}

const variantRoots = {};
for(const [root, info] of designSystem.variants.variants) {
    variantRoots[root] = { kind: info.kind, compounds: info.compounds, compoundsWith: info.compoundsWith };
}

/*
 * `compoundsWith` also accepts a parsed arbitrary variant, in which case the child's `compounds` is
 * computed from the selector rather than looked up. That path is `compoundsForSelectors`, which the
 * Go port reimplements; these probes pin it against the engine so the reimplementation is measured
 * rather than assumed.
 */
const compoundsForSelectorsProbes = [];
{
    const selectors = [
        '&:hover',
        '&:is(p)',
        '&::before',
        '&::after',
        '& p',
        '> img',
        '+ p',
        '~ p',
        '@media(width>=100px)',
        '@supports(display:grid)',
        '@container(width>=100px)',
        '@layer foo',
        '@page',
        '&:has(p)',
        '&:not(:hover)',
        'p',
        '&',
        '&:hover::before',
    ];
    for(const parent of ['not', 'group', 'peer', 'has', 'in']) {
        for(const selector of selectors) {
            compoundsForSelectorsProbes.push({
                parent,
                selector,
                compoundsWith: designSystem.variants.compoundsWith(parent, {
                    kind: 'arbitrary',
                    selector,
                    relative: selector[0] === '>' || selector[0] === '+' || selector[0] === '~',
                }),
            });
        }
    }
}

function serializeModifier(modifier) {
    if(modifier === null || modifier === undefined) return null;
    return { kind: modifier.kind, value: modifier.value };
}

function serializeVariant(variant) {
    switch(variant.kind) {
        case 'arbitrary':
            return { kind: 'arbitrary', selector: variant.selector, relative: Boolean(variant.relative) };
        case 'static':
            return { kind: 'static', root: variant.root };
        case 'functional':
            return {
                kind: 'functional',
                root: variant.root,
                value: variant.value ? { kind: variant.value.kind, value: variant.value.value } : null,
                modifier: serializeModifier(variant.modifier),
            };
        case 'compound':
            return {
                kind: 'compound',
                root: variant.root,
                modifier: serializeModifier(variant.modifier),
                variant: serializeVariant(variant.variant),
            };
        default:
            throw new Error(`unexpected variant kind: ${variant.kind}`);
    }
}

function serializeCandidate(candidate) {
    const common = {
        variants: candidate.variants.map(serializeVariant),
        important: candidate.important,
        raw: candidate.raw,
    };
    switch(candidate.kind) {
        case 'arbitrary':
            return {
                kind: 'arbitrary',
                property: candidate.property,
                value: candidate.value,
                modifier: serializeModifier(candidate.modifier),
                ...common,
            };
        case 'static':
            return { kind: 'static', root: candidate.root, ...common };
        case 'functional':
            return {
                kind: 'functional',
                root: candidate.root,
                value: candidate.value
                    ? candidate.value.kind === 'arbitrary'
                        ? {
                              kind: 'arbitrary',
                              dataType: candidate.value.dataType ?? null,
                              value: candidate.value.value,
                          }
                        : { kind: 'named', value: candidate.value.value, fraction: candidate.value.fraction ?? null }
                    : null,
                modifier: serializeModifier(candidate.modifier),
                ...common,
            };
        default:
            throw new Error(`unexpected candidate kind: ${candidate.kind}`);
    }
}

/*
 * The corpus. Hand-written classes covering each branch of the parser, then every distinct class
 * this repository actually writes, so the suite carries both the constructed edge cases and the
 * real input the exit criterion names.
 */
const syntheticClasses = [
    // Empty and degenerate.
    '',
    '-',
    '--',
    '!',
    '!!',
    ':',
    '::',
    'a:',
    ':a',
    '/',
    'x/',
    '/x',

    // Static.
    'underline',
    'flex',
    'sr-only',
    'box-border',
    'italic',
    'truncate',
    'nonexistent-utility',
    'group',
    'peer',

    // Functional, named values.
    'bg-red-500',
    'text-sm',
    'p-4',
    'm-0',
    'w-full',
    'z-10',
    'gap-x-4',
    'bg-',
    'bg--',
    'p-',
    'w-1/2',
    'w-1/2/3',
    'aspect-16/9',
    'basis-1/3',
    // A named value is the closed alphabet `[a-zA-Z0-9_.%-]`: capitals are in it and `#` is not.
    'bg-Red',
    'bg-#0088cc',

    // The ambiguity that decides this port. Every one of these yields more than one candidate and
    // the order is what picks the winner.
    'border-b',
    'border-t',
    'border-l',
    'border-r',
    'border-x',
    'border-y',
    'border-2',
    'border-b-2',
    'border-b-red-500',
    'border-black',
    'text-red-500',
    'shadow-lg',
    'ring-offset-2',
    'ring-2',
    'inset-x-0',
    'outline-offset-2',
    'divide-x-2',
    'scroll-m-4',
    'space-x-4',
    'grid-cols-3',
    'translate-x-4',
    'bg-linear-to-r',
    'font-bold',

    // Arbitrary values.
    'bg-[#0088cc]',
    'bg-[color:var(--my-color)]',
    'p-[10px]',
    'w-[calc(100%-1rem)]',
    'bg-[]',
    'bg-[ ]',
    'p-[]',
    'bg-[:red]',
    'bg-[color:]',
    'text-[12px]/[1.5]',
    'bg-[url(a_b.png)]',
    "content-['hello_world']",
    'bg-[#0088cc]/50',
    'grid-cols-[1fr_2fr]',
    'shadow-[0_0_0_1px_red]',
    'bg-[rgb(0,0,0)]',
    'w-[calc(1px+2px)]',
    'w-[calc(1px_+_2px)]',
    'm-[-10px]',
    'bg-[var(--a,var(--b))]',
    'bg-[semicolon;bad]',
    'bg-[curly}bad]',
    'bg-[unbalanced(]',
    'bg-[unbalanced)]',
    'nonexistent-[10px]',
    // The root ends at the first `-[`, so a second one stays in the value. A typehint is lowercase letters and
    // dashes only, so `16` before a colon is not one.
    "content-['a-[b]']",
    'aspect-[16:9]',

    // Arbitrary values in the `(…)` shorthand.
    'bg-(--my-var)',
    'bg-(color:--my-var)',
    'bg-(--my-var)/50',
    'bg-()',
    'bg-(notavar)',
    'bg-(color:notavar)',
    'bg-(a:b:--c)',
    'nonexistent-(--v)',

    // Arbitrary properties.
    '[color:red]',
    '[color:red]/50',
    '[color:red]!',
    '[--my-var:red]',
    '[-webkit-line-clamp:3]',
    '[Color:red]',
    '[0:red]',
    '[color]',
    '[:red]',
    '[color:]',
    '[]',
    '[color:red',
    'color:red]',
    '[color:red;bad]',
    '[background:url(a_b.png)]',
    '[color:var(--a)]/[0.5]',

    // Modifiers, the third axis with three states.
    'bg-red-500/50',
    'bg-red-500/[0.5]',
    'bg-red-500/[var(--a)]',
    'bg-red-500/(--a)',
    'text-sm/none',
    'text-sm/6',
    'text-sm/[1.5]',
    'bg-red-500/50/50',
    'bg-red-500/',
    'bg-red-500/[]',
    'bg-red-500/()',
    'bg-red-500/(notavar)',
    'bg-red-500/!',
    'text-[12px]/none',
    // An empty third part is falsy upstream, so it does not reject the class.
    'bg-red-500/50/',

    // Importance, both spellings.
    'underline!',
    '!underline',
    'bg-red-500!',
    '!bg-red-500',
    'bg-red-500/50!',
    '!bg-red-500/50',
    'underline!!',
    '!!underline',
    '!',
    'flex!',
    // The trailing `!` is taken and the leading one is then part of the base, which names no utility.
    '!flex!',

    // Variants: static.
    'hover:underline',
    'hover:focus:underline',
    'sm:flex',
    'dark:bg-black',
    'first:underline',
    'nonexistent:underline',
    'hover:hover:underline',
    'motion-safe:underline',
    'print:hidden',
    'rtl:text-right',
    // A static variant given a value is no variant.
    'hover-foo:flex',

    // Variants: functional.
    'aria-disabled:underline',
    'aria-[disabled]:underline',
    'data-[state=open]:flex',
    'supports-[display:grid]:flex',
    'min-[400px]:flex',
    'max-sm:flex',
    'nth-3:flex',
    'nth-[2n+1]:flex',
    '@container:flex',
    '@lg:flex',
    '@max-lg:flex',
    '@[400px]:flex',
    '@-lg:flex',
    '@:flex',
    'data-[]:flex',
    'data-():flex',
    'data-(--a):flex',
    'aria-(--a):flex',
    'supports-(--a):flex',

    // Variants: compound.
    'group-hover:underline',
    'peer-focus:underline',
    'has-[p]:flex',
    'group-hover/name:underline',
    'not-hover:underline',
    'in-[p]:flex',
    'not-group-hover/name:flex',
    'has-hover:flex',
    'group-[&_p]:flex',
    'group-hover/foo/bar:flex',
    'group-:flex',
    'not-:flex',
    'has-:flex',
    'group-nonexistent:flex',
    'not-[&::before]:flex',
    'has-[&::before]:flex',
    'group-[&::before]:flex',
    'peer-[&_p]:flex',
    'not-*:flex',
    'has-*:flex',

    // Variants: arbitrary.
    '[&_p]:flex',
    '[p]:flex',
    '[>_img]:flex',
    '[+_p]:flex',
    '[~_p]:flex',
    '[@media(width>=100px)]:flex',
    '[@media(width>=100px){&:hover}]:flex',
    '[]:flex',
    '[_]:flex',
    '[&]:flex',
    '[@supports(display:grid)]:flex',
    '[&:hover]:[&:focus]:flex',
    '[&{color:red}]:flex',
    // An at-rule carrying a selector, otherwise a valid arbitrary value, is still rejected.
    '[@supports(display:grid)&]:flex',

    // Combinations.
    'hover:bg-red-500/50!',
    'dark:hover:bg-[#0088cc]/[0.5]!',
    'group-hover/name:data-[state=open]:bg-red-500/50!',
    'sm:hover:focus:border-b-2',
    '!sm:hover:border-b',
    'hover:[color:red]',
    'hover:[color:red]/50!',

    // Underscore decoding, which routes through decodeArbitraryValue.
    'bg-[url(https://example.com/a_b.png)]',
    "font-['Comic_Sans']",
    'content-[a\\_b]',
    'bg-[a_b]',
    'grid-cols-[repeat(2,_minmax(0,_1fr))]',
    'shadow-[inset_0_1px_--theme(--color-white/15%)]',
    'w-[calc(100%---spacing(2))]',
    'bg-[theme(--color-red-500)]',
    'w-[--spacing(2)]',
    'w-[var(--a_b)]',
    'w-[var(--a,_1px)]',
];

const cases = [];
const seen = new Set();

/*
 * A class that reads as nothing is a real assertion: the port must also read it as nothing, and
 * `bg-[]` reading as a candidate would be a defect.
 */
function record(name, source, className) {
    if(seen.has(className)) return;
    seen.add(className);
    let candidates = null;
    let threw = null;
    try {
        candidates = [...designSystem.parseCandidate(className)].map(serializeCandidate);
    }
    catch(error) {
        threw = String(error?.message ?? error);
    }
    cases.push({
        name,
        source,
        input: className,
        candidates,
        threw,
        ambiguous: candidates !== null && candidates.length > 1,
    });
}

for(const className of syntheticClasses) {
    record(className === '' ? '<empty>' : className, 'synthetic', className);
}

/*
 * Real classes, cut to the ones that test something the hand-written cases above do not (#1mcvp3r).
 *
 * The fixture once recorded every class the planted tree writes, 4,750 of them, and a sweep of 3,466
 * more crossing every utility root with thirteen suffixes. Mutants planted in ParseCandidate and the code
 * it calls say what those bought: the hand-written cases kill every mutant either half killed but one,
 * `isValidNamedValue` refusing `%`, which only a class the tree writes catches, `font-stretch-90%` among
 * them. So the sweep is gone, and from the tree a class is kept when one of its readings carries a named
 * value or modifier written with a character beyond lowercase letters, digits and `-`, the part of the
 * named-value alphabet no hand-written case writes (`%`, `.`, `_`, capitals).
 */
const corpusClasses = corpusListArgument ? JSON.parse(NodeFileSystem.readFileSync(corpusListArgument, 'utf8')) : [];
const beyondPlainAlphabet = /[^a-z0-9-]/;
function writesTheWholeAlphabet(candidates) {
    return candidates.some(
        (candidate) =>
            (candidate.value?.kind === 'named' && beyondPlainAlphabet.test(candidate.value.value)) ||
            (candidate.modifier?.kind === 'named' && beyondPlainAlphabet.test(candidate.modifier.value)),
    );
}
for(const className of corpusClasses) {
    if(seen.has(className)) continue;
    let candidates;
    try {
        candidates = [...designSystem.parseCandidate(className)].map(serializeCandidate);
    }
    catch {
        candidates = null;
    }
    if(candidates !== null && !writesTheWholeAlphabet(candidates)) continue;
    record(className, 'repository', className);
}

const ambiguousCount = cases.filter((testCase) => testCase.ambiguous).length;
const repositoryCases = cases.filter((testCase) => testCase.source === 'repository');
const ambiguousRepositoryCount = repositoryCases.filter((testCase) => testCase.ambiguous).length;

/*
 * Volume assertions. A fixture that captured almost nothing looks exactly like a fixture that
 * captured everything and agreed, so the counts that make the suite meaningful are asserted here
 * rather than hoped for.
 */
const failures = [];

/*
 * The root counts alone cannot tell whether this repository's stylesheets loaded. Tailwind registers
 * its ~1,201 built-in utility roots from JavaScript, not from CSS, so pointing this tool at a
 * stylesheet that imports nothing still reports 1,201 roots and 83 variants. That was measured, not
 * assumed: a control run against an empty theme passed a `>= 500` assertion comfortably, which is
 * how this check was found to be worthless in its first form.
 *
 * What actually discriminates is the delta. The repository's own `@utility` blocks, `@custom-variant`
 * blocks and `@theme` breakpoints contribute roots the framework alone never registers, so a handful
 * of them are named here as markers. If the theme graph fails to load, these disappear and the
 * capture stops rather than quietly describing framework defaults while claiming to describe this
 * repository.
 *
 * They name the planted theme's, collapse/testdata/planted_repository/styles, which is what the
 * committed fixture is captured on: utilities from its utilities.css, including `wash-`, the root of
 * the dashed scale `wash--*`, and variants from its variants.css and its two breakpoints, `tablet`
 * and `desk`. The framework's own `sm` to `2xl` are not markers, since a theme importing nothing
 * registers them too. Capturing another theme means naming its markers here.
 */
const repositoryUtilityMarkers = ['card-frame', 'scroll-quiet', 'halo-on', 'wash-', 'stack', 'cluster', 'tint'];
const repositoryVariantMarkers = ['compact', 'pressed', 'pointer-fine', 'tablet', 'desk'];

if(Object.keys(utilityRoots).length < 500) {
    failures.push(`only ${Object.keys(utilityRoots).length} utility roots; even the framework defaults are missing`);
}
if(Object.keys(variantRoots).length < 50) {
    failures.push(`only ${Object.keys(variantRoots).length} variant roots; even the framework defaults are missing`);
}
if(themeEntry) {
    const missingUtilities = repositoryUtilityMarkers.filter((marker) => !(marker in utilityRoots));
    if(missingUtilities.length > 0) {
        failures.push(
            `the repository's own @utility roots are absent (${missingUtilities.join(', ')}); ` +
                'the theme entry point was named but its @import graph did not load, so these tables are framework defaults',
        );
    }
    const missingVariants = repositoryVariantMarkers.filter((marker) => !(marker in variantRoots));
    if(missingVariants.length > 0) {
        failures.push(
            `the repository's own breakpoint variants are absent (${missingVariants.join(', ')}); ` +
                'the @theme block did not load',
        );
    }
}
if(ambiguousCount < 50) {
    failures.push(`only ${ambiguousCount} ambiguous classes; the ordering claim rests on too few`);
}
if(corpusListArgument && corpusClasses.length < 100) {
    failures.push(`only ${corpusClasses.length} corpus classes; the corpus scan found the wrong directory`);
}
if(failures.length > 0) {
    for(const failure of failures) process.stderr.write(`${failure}\n`);
    process.exit(4);
}

process.stdout.write(
    JSON.stringify(
        {
            tailwindVersion: packageJson.version,
            parseCandidateResolvedByIdentity: true,
            themeEntry: themeEntryArgument,
            utilityRootCount: Object.keys(utilityRoots).length,
            variantRootCount: Object.keys(variantRoots).length,
            repositoryUtilityMarkers,
            repositoryVariantMarkers,
            corpusClassCount: corpusClasses.length,
            repositoryClassCount: repositoryCases.length,
            ambiguousCount,
            ambiguousRepositoryCount,
            utilityRoots,
            variantRoots,
            compoundsForSelectorsProbes,
            cases,
        },
        null,
        2,
    ) + '\n',
);
