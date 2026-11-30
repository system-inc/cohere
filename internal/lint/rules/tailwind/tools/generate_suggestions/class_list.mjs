/*
 * Record one design system's `getClassList()`, the oracle BuildClassList is held to (#15swfzq unit 1b).
 *
 * One line per class, `name<TAB>modifiers`, the modifiers space-separated and sorted, the lines sorted
 * by name, printed as the one JSON document `{"lines": [...]}`. fixture_parts keeps that document as
 * plain parts under 50 KB (#7nf1r8v), a class to a line, so a diff reads class by class; compressed
 * fixtures never land on cohere, which is public.
 *
 * The first line is a header naming the Tailwind version and the entry point, which the test reads to
 * load the same design system the list was captured from.
 *
 * Usage:
 *
 *   node internal/lint/rules/tailwind/tools/generate_suggestions/class_list.mjs <theme.css> \
 *       [--resolve-root <dir>] | go run ./internal/lint/rules/tailwind/tools/fixture_parts <fixture directory>
 */

import { loadDesignSystem } from '../generate_descriptors/loader.mjs';

const entryPointArgument = process.argv[2];
if(!entryPointArgument) {
    process.stderr.write('usage: class_list.mjs <theme.css> [--resolve-root <dir>]\n');
    process.exit(2);
}

function flagValue(name) {
    const index = process.argv.indexOf(name);
    return index === -1 ? undefined : process.argv[index + 1];
}

const { designSystem, tailwindVersion, recordedEntryPoint } = await loadDesignSystem(
    entryPointArgument,
    flagValue('--resolve-root'),
);

const lines = designSystem
    .getClassList()
    .map(([name, meta]) => `${name}\t${[...meta.modifiers].sort().join(' ')}`)
    .sort((left, right) => (left < right ? -1 : left > right ? 1 : 0));

process.stdout.write(
    JSON.stringify({ lines: [`# tailwind ${tailwindVersion} entry ${recordedEntryPoint}`, ...lines] }) + '\n',
);
