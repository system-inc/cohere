/*
 * The engine side of the Tier 2 differential: `{order, count}` for every class, on every design
 * system, as the shipped Tailwind computes it.
 *
 * This is not another component fixture. Six components already carry their own engine-verified
 * corpora and each of those hands Go a value it has already decoded: `descriptor_fixtures.json`
 * supplies a parsed `{kind, root, value, modifier}` and asks only whether `Table.Lookup` maps it to
 * the right reading. That is the right shape for testing a lookup and it cannot see the seam. A
 * class is a *string*, and turning the string into the candidate is `ParseCandidate`'s job, so a
 * suite that starts from a candidate has tested both halves and never the join between them.
 *
 * `segment` is the recorded precedent: it was verified exclusively through `InferDataType`, which
 * launders its errors, and mutations to it changed nothing observable. A component reachable only
 * through its caller is not tested, and neither is a *seam* reachable only through a fixture that
 * has already crossed it.
 *
 * So this file captures the one thing no component fixture can: the class name, and the answer.
 * What happens in between is entirely the Go side's problem, which is the point.
 *
 * The registry's answers are no longer here. They are the readings oracle's (tools/generate_readings),
 * which asks Tailwind about the registry once per theme, and the cross-system divergence is computed
 * from the two oracles by the test (#1mcvp3r). This file keeps what only it records: each repository's
 * corpus and the registration tables the Go parser is handed.
 *
 * Usage:
 *
 *   node internal/lint/rules/tailwind/tools/generate_class_order/enumerate.mjs <systems.json> [--resolve-root <dir>]
 *
 * Each entry of systems.json is `{name, path, corpusRoot}`: the stylesheet, and the tree its corpus is
 * harvested from, both relative to the working directory. `--resolve-root` names a directory whose
 * node_modules holds tailwindcss, for a theme with no install above it.
 *
 * Writes the fixture to stdout and its progress to stderr.
 */

import * as NodeFileSystem from 'node:fs';
import * as NodePath from 'node:path';
import { locate, recordBeside } from '../corpus.mjs';
import { loadDesignSystem, readingOf } from '../generate_descriptors/loader.mjs';

const systemsArgument = process.argv[2];
if(!systemsArgument) {
    process.stderr.write('usage: enumerate.mjs <systems.json> [--resolve-root <dir>]\n');
    process.exit(2);
}
const resolveRootFlagIndex = process.argv.indexOf('--resolve-root');
const resolveRootArgument = resolveRootFlagIndex >= 0 ? process.argv[resolveRootFlagIndex + 1] : undefined;

const systemDefinitions = JSON.parse(NodeFileSystem.readFileSync(NodePath.resolve(systemsArgument), 'utf8'));
if(!Array.isArray(systemDefinitions) || systemDefinitions.length < 2) {
    // Two is the floor rather than a preference. One design system is not a population: the entire
    // argument for this port is that two repositories on the same Tailwind resolve differently, and
    // a harness that can only see one of them cannot observe the defect it exists to catch.
    process.stderr.write('enumerate.mjs: at least two design systems are required; one is not a population\n');
    process.exit(2);
}

/*
 * The corpus: the classes the repository actually writes.
 *
 * Carried alongside the registry, whose answers the readings oracle holds, because they are different
 * populations and only one of them contains the case this harness was built to refuse to score. The registry has
 * no null readings by construction, every entry in it being a class the engine advertised. The
 * corpus does: 8 of 4,972 distinct classes on the public theme return null, and those are precisely where a
 * differential that reads silence as agreement would be blind.
 *
 * Scanned the same way `generate_descriptors/extract.mjs` scans, so the two populations are
 * comparable and the null figure this harness asserts against is the same figure that one measured.
 */
function scanCorpus(entryPoint, corpusRootArgument) {
    // Named when given, since a theme under testdata keeps its corpus beside it rather than four
    // directories up. Otherwise `<repo>/app/_theme/styles/theme.css` -> `<repo>`.
    const corpusRoot = corpusRootArgument
        ? locate(corpusRootArgument).path
        : NodePath.dirname(NodePath.dirname(NodePath.dirname(NodePath.dirname(entryPoint))));
    const distinctClasses = new Set();
    let occurrences = 0;

    function scanDirectory(directory, depth) {
        if(depth > 8) return;
        let entries;
        try {
            entries = NodeFileSystem.readdirSync(directory, { withFileTypes: true });
        }
        catch {
            return;
        }
        for(const entry of entries) {
            if(entry.name.startsWith('.') || entry.name === 'node_modules') continue;
            const fullPath = NodePath.join(directory, entry.name);
            if(entry.isDirectory()) {
                scanDirectory(fullPath, depth + 1);
                continue;
            }
            if(!entry.name.endsWith('.tsx') && !entry.name.endsWith('.ts')) continue;
            let contents;
            try {
                contents = NodeFileSystem.readFileSync(fullPath, 'utf8');
            }
            catch {
                continue;
            }
            for(const match of contents.matchAll(/className="([^"]*)"/g)) {
                for(const className of match[1].split(/\s+/)) {
                    if(className.length === 0) continue;
                    occurrences++;
                    distinctClasses.add(className);
                }
            }
        }
    }

    scanDirectory(corpusRoot, 0);
    return { corpusRoot, occurrences, classNames: Array.from(distinctClasses).sort() };
}

/*
 * The registration tables the Go parser needs.
 *
 * `ParseCandidate` takes a `DesignSystem` and asks it four questions, and the answers are per
 * repository. They are captured here, in this fixture, rather than borrowed from
 * `candidate_fixtures.json`: that file belongs to the candidate parser's own suite and its shape is
 * that author's to change. A harness whose population silently depends on another component's
 * fixture breaks when that component is refactored, and the break looks like a differential finding.
 */
function registrationTables(designSystem) {
    /*
     * Utility roots and their registration kinds, read off the engine's own registry.
     *
     * Reached through `utilities.utilities`, the backing Map from root to its declarations, rather
     * than reconstructed from `getClassList()`. The registry advertises *names* and the parser asks
     * about *roots*: `bg-red-500` is the entry and `bg` is the root, and recovering one from the
     * other means re-implementing the split the parser is under test for.
     *
     * A root can hold both kinds. `flex` is a static utility and also a functional one, so the value
     * is a list rather than a single kind, and collapsing it would make `HasUtility(root, kind)`
     * answer for the wrong registration on every root that carries two.
     */
    const utilityRoots = {};
    for(const [root, declarations] of designSystem.utilities.utilities) {
        const kinds = new Set();
        for(const declaration of Array.isArray(declarations) ? declarations : [declarations]) {
            if(declaration?.kind === 'static' || declaration?.kind === 'functional') kinds.add(declaration.kind);
        }
        if(kinds.size > 0) utilityRoots[root] = Array.from(kinds).sort();
    }

    if(Object.keys(utilityRoots).length === 0) {
        // Loud rather than empty. An empty utility table makes every class parse as nothing, the Go
        // side declines everything, and the run reports total silence — which this harness fails on
        // by design, but it would fail naming the wrong cause.
        process.stderr.write(
            'enumerate.mjs: the utility registry could not be read; the parser tables would be empty\n',
        );
        process.exit(3);
    }

    /*
     * The variant table, including both compound bitmasks.
     *
     * `compounds` is what a variant produces and `compoundsWith` is what it accepts, and they are
     * different numbers on the same variant: `not` is `2` and `3`. Capturing one and inferring the
     * other would make every compound-variant parse agree for the wrong reason.
     */
    const variantRoots = {};
    for(const [root, variant] of designSystem.variants.entries()) {
        variantRoots[root] = {
            kind: variant?.kind ?? 'static',
            compounds: variant?.compounds ?? 0,
            compoundsWith: variant?.compoundsWith ?? 0,
        };
    }

    // `theme.prefix` is `null` when unset and the parser's contract is an empty string, so the
    // coercion happens here rather than being left for each consumer to get right separately.
    return { prefix: designSystem.theme?.prefix ?? '', utilityRoots, variantRoots };
}

const systems = [];
for(const definition of systemDefinitions) {
    process.stderr.write(`enumerate.mjs: loading ${definition.name}\n`);
    const { designSystem, tailwindVersion, entryPoint, recordedEntryPoint } = await loadDesignSystem(
        definition.path,
        resolveRootArgument,
    );

    const corpus = scanCorpus(entryPoint, definition.corpusRoot);

    /*
     * The corpus cases, with their readings interned.
     *
     * Each distinct reading is written once and each case holds an index into them. A null reading gets
     * an index too, rather than a missing field: `readingIndex: -1` is the engine having no answer, and
     * it is a value in the same column as every other answer instead of an absence a reader has to
     * notice. This harness exists to refuse to score silence as agreement, and it would be a poor start
     * to spell silence as a field that is not there.
     */
    const readingKeys = new Map();
    const readings = [];
    function internReading(reading) {
        if(reading === null) return -1;
        const key = `[${reading.order.join(',')}]#${reading.count}`;
        const existing = readingKeys.get(key);
        if(existing !== undefined) return existing;
        const index = readings.length;
        readings.push({ order: reading.order, count: reading.count });
        readingKeys.set(key, index);
        return index;
    }

    const corpusCases = [];
    let corpusNullCount = 0;
    const corpusNullExamples = [];
    for(const className of corpus.classNames) {
        const reading = readingOf(designSystem, className);
        if(reading === null) {
            corpusNullCount++;
            if(corpusNullExamples.length < 25) corpusNullExamples.push(className);
        }
        corpusCases.push({ className, readingIndex: internReading(reading) });
    }

    process.stderr.write(
        `  ${definition.name}: ${corpus.classNames.length} corpus, ${corpusNullCount} corpus nulls\n`,
    );

    systems.push({
        name: definition.name,
        entryPoint: recordedEntryPoint,
        tailwindVersion,
        corpusRoot: recordBeside(definition.path, corpus.corpusRoot),
        counts: {
            corpusOccurrences: corpus.occurrences,
            corpusClasses: corpus.classNames.length,
            corpusNullReadings: corpusNullCount,
            distinctReadings: readings.length,
        },
        corpusNullExamples,
        registration: registrationTables(designSystem),
        readings,
        corpusCases,
    });
}

process.stdout.write(
    JSON.stringify(
        {
            tailwindVersion: systems[0].tailwindVersion,
            groundTruth: 'compileAstNodes',
            systems,
        },
        null,
        0,
    ) + '\n',
);
