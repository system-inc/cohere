/*
 * Asks the real Tailwind which classes it compiles, for generate_descriptor_base's measurement of its rows.
 *
 * A row is kept when it alone answers a class, and a class only counts when Tailwind compiles it: a row answers
 * whatever reaches it, so a class Tailwind refuses, such as `rounded-4`, would otherwise keep a row for
 * answering it. The classes arrive on standard input as one JSON array, so a run costs one design-system load,
 * and the answer is one JSON object: the Tailwind version, and for each class in order whether
 * `candidatesToCss` gave it any css.
 *
 * Usage:
 *
 *   node internal/typescript_language/rules/tailwind/tools/generate_descriptor_base/compiles.mjs <theme.css> \
 *       --resolve-root <directory holding node_modules/tailwindcss> < classes.json
 */

import * as NodeFileSystem from 'node:fs';
import { loadDesignSystem } from '../generate_descriptors/loader.mjs';

const entryPointArgument = process.argv[2];
const resolveRootIndex = process.argv.indexOf('--resolve-root');
if(!entryPointArgument || resolveRootIndex === -1 || !process.argv[resolveRootIndex + 1]) {
    process.stderr.write('usage: compiles.mjs <theme.css> --resolve-root <dir> < classes.json\n');
    process.exit(2);
}

const classes = JSON.parse(NodeFileSystem.readFileSync(0, 'utf8'));
if(!Array.isArray(classes) || classes.some((className) => typeof className !== 'string')) {
    process.stderr.write('compiles.mjs: standard input is not a JSON array of class names\n');
    process.exit(2);
}

const { designSystem, tailwindVersion } = await loadDesignSystem(
    entryPointArgument,
    process.argv[resolveRootIndex + 1],
);
const css = designSystem.candidatesToCss(classes);

process.stdout.write(
    JSON.stringify({ tailwindVersion, compiles: css.map((output) => output !== null && output !== '') }) + '\n',
);
