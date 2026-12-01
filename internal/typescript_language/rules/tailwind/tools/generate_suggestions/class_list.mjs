/*
 * Record one design system's `getClassList()` as a digest per root, the oracle BuildClassList is held to
 * (#15swfzq unit 1b, #1mcvp3r).
 *
 * The test compares the list for equality, so it needs a fingerprint rather than a copy: the copy was about
 * 1.5 MB a theme, and a digest per root still names where the lists part. Each class is a line,
 * `name<TAB>modifiers`, the modifiers space-separated and sorted; a root's lines, sorted by name, are joined
 * a line each with a trailing newline, and its digest is the first 16 hex digits of their SHA-256. The test
 * computes the same from BuildClassList with answerDigest. Sorting is by UTF-16 code unit here and by byte
 * there, which agree on the ASCII every class name is written in.
 *
 * # Which root a class is under
 *
 * A class is under the longest functional root it equals or extends at a dash, as `bg-red-500` is under
 * `bg` and `inset-x-4` under `inset-x`, and a negative one under that root with its dash, `-inset-x-4` under
 * `-inset-x`. A class that extends no functional root, a static such as `table-cell`, is a root of its own.
 * No root of its own extends a functional root, so the test finds the same grouping by taking, for each
 * class it builds, the longest recorded root the class equals or extends, without knowing which roots are
 * functional.
 *
 * The file opens with a header naming the Tailwind version and the entry point, which the test reads to load
 * the same design system, and one counting the classes, so a root lost here and from the record together is
 * still a failure. Then a root, a tab and its digest on each line, sorted by root.
 *
 * Usage, from the repository root:
 *
 *   node internal/typescript_language/rules/tailwind/tools/generate_suggestions/class_list.mjs <theme.css> <digest file> \
 *       [--resolve-root <dir>] [--check | --root <root> [--ours <file>]]
 *
 * The first writes the digest file. `--check` writes nothing and fails, naming each root, unless the
 * committed file is what Tailwind answers now. `--root` writes nothing and prints Tailwind's lines for one
 * root, which is what a red digest is read against: the test prints our lines for the first root that
 * differs, and `--ours` given a file of them prints the difference, `-` before a line only Tailwind lists
 * and `+` before one only ours does.
 */

import * as NodeCrypto from 'node:crypto';
import * as NodeFileSystem from 'node:fs';
import { locate } from '../corpus.mjs';
import { loadDesignSystem } from '../generate_descriptors/loader.mjs';

const usage =
    'usage: class_list.mjs <theme.css> <digest file> [--resolve-root <dir>] [--check | --root <root> [--ours <file>]]\n';
const positionalArguments = [];
let resolveRootArgument;
let check = false;
let rootArgument;
let oursArgument;
for(let index = 2; index < process.argv.length; index++) {
    const argument = process.argv[index];
    if(argument === '--resolve-root') {
        resolveRootArgument = process.argv[++index];
    }
    else if(argument === '--check') {
        check = true;
    }
    else if(argument === '--root') {
        rootArgument = process.argv[++index];
    }
    else if(argument === '--ours') {
        oursArgument = process.argv[++index];
    }
    else {
        positionalArguments.push(argument);
    }
}
const [entryPointArgument, outputArgument] = positionalArguments;
if(
    !entryPointArgument ||
    !outputArgument ||
    positionalArguments.length !== 2 ||
    (check && rootArgument !== undefined) ||
    (oursArgument !== undefined && rootArgument === undefined)
) {
    process.stderr.write(usage);
    process.exit(2);
}

const { designSystem, tailwindVersion, recordedEntryPoint } = await loadDesignSystem(
    entryPointArgument,
    resolveRootArgument,
);

const functionalRoots = new Set(designSystem.utilities.keys('functional'));

// rootOf is the root a class is under: the longest functional root it equals or extends at a dash, with the
// class's own leading dash, or the class itself when it extends none.
function rootOf(name) {
    const negative = name.startsWith('-');
    const bare = negative ? name.slice(1) : name;
    let candidate = bare;
    while(!functionalRoots.has(candidate)) {
        const dash = candidate.lastIndexOf('-');
        if(dash <= 0) return name;
        candidate = candidate.slice(0, dash);
    }
    return (negative ? '-' : '') + candidate;
}

function compare(left, right) {
    return left < right ? -1 : left > right ? 1 : 0;
}

const classList = designSystem.getClassList();
const linesByRoot = new Map();
for(const [name, meta] of classList) {
    const root = rootOf(name);
    if(!linesByRoot.has(root)) linesByRoot.set(root, []);
    linesByRoot.get(root).push(`${name}\t${[...meta.modifiers].sort().join(' ')}`);
}
for(const lines of linesByRoot.values()) lines.sort(compare);

if(rootArgument !== undefined) {
    const tailwindLines = linesByRoot.get(rootArgument) ?? [];
    if(oursArgument === undefined) {
        process.stdout.write(tailwindLines.map((line) => `${line}\n`).join(''));
        process.exit(0);
    }
    // A line copied out of a test's log keeps its indentation, which no class begins with.
    const ourLines = NodeFileSystem.readFileSync(oursArgument, 'utf8')
        .split('\n')
        .map((line) => line.trimStart())
        .filter((line) => line !== '');
    const tailwindSet = new Set(tailwindLines);
    const ourSet = new Set(ourLines);
    const difference = [
        ...tailwindLines.filter((line) => !ourSet.has(line)).map((line) => `- ${line}`),
        ...ourLines.filter((line) => !tailwindSet.has(line)).map((line) => `+ ${line}`),
    ];
    process.stdout.write(difference.map((line) => `${line}\n`).join(''));
    process.stderr.write(
        `${rootArgument}: Tailwind lists ${tailwindLines.length} classes, ours ${ourLines.length}, ` +
            `${difference.length} lines differ\n`,
    );
    process.exit(difference.length === 0 ? 0 : 1);
}

function digest(lines) {
    return NodeCrypto.createHash('sha256')
        .update(lines.map((line) => `${line}\n`).join(''))
        .digest('hex')
        .slice(0, 16);
}

const roots = [...linesByRoot.keys()].sort(compare);
const record =
    `# tailwind ${tailwindVersion} entry ${recordedEntryPoint}\n` +
    `# classes ${classList.length}\n` +
    roots.map((root) => `${root}\t${digest(linesByRoot.get(root))}\n`).join('');

const output = locate(outputArgument);
const summary = `${classList.length} classes under ${roots.length} roots`;
if(check) {
    const committed = NodeFileSystem.existsSync(output.path) ? NodeFileSystem.readFileSync(output.path, 'utf8') : '';
    if(committed === record) {
        process.stderr.write(`${output.recorded} matches ${recordedEntryPoint}: ${summary}\n`);
        process.exit(0);
    }
    const recordedLines = new Set(committed.split('\n'));
    const freshLines = new Set(record.split('\n'));
    const differences = [
        ...[...freshLines].filter((line) => line !== '' && !recordedLines.has(line)).map((line) => `now ${line}`),
        ...[...recordedLines].filter((line) => line !== '' && !freshLines.has(line)).map((line) => `was ${line}`),
    ];
    process.stderr.write(
        `${output.recorded} is stale against ${recordedEntryPoint} on Tailwind ${tailwindVersion}:\n` +
            differences.map((line) => `  ${line}\n`).join('') +
            'Re-run without --check and read the diff.\n',
    );
    process.exit(1);
}
NodeFileSystem.writeFileSync(output.path, record);
process.stderr.write(`wrote ${output.recorded}: ${summary}\n`);
