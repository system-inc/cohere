/*
 * The parser's half of the Tier 2 differential: the registration tables `ParseCandidate` is handed, on
 * every design system, as the shipped Tailwind registers them.
 *
 * The differential starts from a class *string* and ends at `{order, count}`, because turning the string
 * into a candidate is `ParseCandidate`'s job, and a suite that starts from a candidate already decoded has
 * tested both halves and never the join between them. `segment` is the recorded precedent: verified only
 * through `InferDataType`, which launders its errors, so mutations to it changed nothing observable.
 *
 * The classes and Tailwind's answers are not here. They are the readings oracle's
 * (tools/generate_readings), which asks Tailwind about the registry and each repository's corpus once per
 * theme, the corpus read from the repository's own tree rather than copied out of it, and the
 * cross-system divergence is computed from the two oracles by the test (#1mcvp3r). This file keeps what
 * only it records: the answers to the parser's questions, per repository.
 *
 * Usage:
 *
 *   node internal/typescript_language/rules/tailwind/tools/generate_class_order/enumerate.mjs <systems.json> [--resolve-root <dir>]
 *
 * Each entry of systems.json names a design system, `name`, and its stylesheet, `path`, relative to the
 * working directory; the rest of an entry is for the extractors generate_class_order also runs.
 * `--resolve-root` names a directory whose node_modules holds tailwindcss, for a theme with no install
 * above it.
 *
 * Writes the fixture to stdout and its progress to stderr.
 */

import * as NodeFileSystem from 'node:fs';
import * as NodePath from 'node:path';
import { loadDesignSystem } from '../generate_descriptors/loader.mjs';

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
    const { designSystem, tailwindVersion, recordedEntryPoint } = await loadDesignSystem(
        definition.path,
        resolveRootArgument,
    );

    systems.push({
        name: definition.name,
        entryPoint: recordedEntryPoint,
        tailwindVersion,
        registration: registrationTables(designSystem),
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
