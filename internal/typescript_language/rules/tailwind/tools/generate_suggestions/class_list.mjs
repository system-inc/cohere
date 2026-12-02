/*
 * Record one design system's `getClassList()` as a list a person can read, the oracle BuildClassList is held
 * to (#15swfzq unit 1b, #fje72wc).
 *
 * The test compares ours to this record class for class, each class's modifiers as a set, and when they part
 * it prints the classes and modifiers on each side, so the record keeps every class rather than a digest of
 * them. It stays small by writing a root's classes as the root and its values, and a value list several
 * roots share once, under a name.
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
 * # The record
 *
 * The file opens with a header naming the Tailwind version and the entry point, which the test reads to load
 * the same design system. Then each shared list, `{name} = values`, sorted by name, and then a line for each
 * root, sorted by root:
 *
 *   {--color} = red-50 red-100 ...
 *   bg: inherit current transparent {--color} / {0..100}
 *   table-cell
 *
 * A root's line is its values, each making the class `root-value` and `(bare)` making the root alone, then
 * `/` and the modifiers each of those classes accepts, when it accepts any. A root whose classes accept
 * different modifiers is a line for each set. A line that is a root alone lists only the bare root, with no
 * modifiers. `{name}` stands for every value written under it: a list is named for the theme namespace whose
 * keys it holds, as `{--color}`, or else for its first and last value, as `{0..96}`. A line that begins with
 * spaces continues the one above, so no line runs much past a hundred columns.
 *
 * Values are written in Tailwind's order, which sorts numbers by value, and modifiers in the order Tailwind
 * offers them; the test reads both as sets.
 *
 * # A record beside another
 *
 * `--beside <record>` writes a theme's list as another theme's record and the difference: a header line
 * `# beside <record's file name>`, then only the roots whose classes or modifiers differ from that record's,
 * each written whole, and `root: (unlisted)` for a root it lists that this theme lists nothing under. The
 * synthetic theme is written beside the public one, so its record holds what makes the two themes' lists
 * differ, which is what shows the list is built from the run's theme, and still says every class it lists.
 * Its shared lists are its own, so `{--color}` in it is this theme's colors.
 *
 * Usage, from the repository root:
 *
 *   node internal/typescript_language/rules/tailwind/tools/generate_suggestions/class_list.mjs <theme.css> <record> \
 *       [--resolve-root <dir>] [--beside <record>] [--check]
 *
 * The first writes the record. `--check` writes nothing and fails, naming each line that moved, unless the
 * committed record is what Tailwind answers now.
 */

import * as NodeFileSystem from 'node:fs';
import * as NodePath from 'node:path';
import { locate } from '../corpus.mjs';
import { loadDesignSystem } from '../generate_descriptors/loader.mjs';

const usage = 'usage: class_list.mjs <theme.css> <record> [--resolve-root <dir>] [--beside <record>] [--check]\n';
const positionalArguments = [];
let resolveRootArgument;
let besideArgument;
let check = false;
for(let index = 2; index < process.argv.length; index++) {
    const argument = process.argv[index];
    if(argument === '--resolve-root') {
        resolveRootArgument = process.argv[++index];
    }
    else if(argument === '--beside') {
        besideArgument = process.argv[++index];
    }
    else if(argument === '--check') {
        check = true;
    }
    else {
        positionalArguments.push(argument);
    }
}
const [entryPointArgument, outputArgument] = positionalArguments;
if(!entryPointArgument || !outputArgument || positionalArguments.length !== 2) {
    process.stderr.write(usage);
    process.exit(2);
}

const { designSystem, tailwindVersion, recordedEntryPoint } = await loadDesignSystem(
    entryPointArgument,
    resolveRootArgument,
);

// The token a root's line writes for the root alone. No class holds a parenthesis, so it is never a value.
const bareToken = '(bare)';
// A shared list is written once only when it holds at least minimumShared values and saves at least
// minimumSaving bytes, so a short list stays on the lines that hold it, where it is read without a lookup.
const minimumShared = 4;
const minimumSaving = 200;
const lineWidth = 100;

// rootOf is the root a class is under in a design system whose functional roots are functionalRoots: the
// longest functional root it equals or extends at a dash, with the class's own leading dash, or the class
// itself when it extends none.
function rootOf(name, functionalRoots) {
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

// classLinesByRoot is each root's classes in a design system, a `name<TAB>modifiers` line each with the
// modifiers sorted, the lines sorted: what two themes' lists are compared by, root for root.
function classLinesByRoot(system) {
    const functionalRoots = new Set(system.utilities.keys('functional'));
    const linesByRoot = new Map();
    for(const [name, meta] of system.getClassList()) {
        const root = rootOf(name, functionalRoots);
        if(!linesByRoot.has(root)) linesByRoot.set(root, []);
        linesByRoot.get(root).push(`${name}\t${[...meta.modifiers].sort(compare).join(' ')}`);
    }
    for(const lines of linesByRoot.values()) lines.sort(compare);
    return linesByRoot;
}

// A root's classes, a line for each set of modifiers they accept, in Tailwind's order. A line's values and
// its modifiers are each a sequence the shared lists are drawn from.
const functionalRoots = new Set(designSystem.utilities.keys('functional'));
const classList = designSystem.getClassList();
const linesByRoot = new Map();
for(const [name, meta] of classList) {
    const root = rootOf(name, functionalRoots);
    const value = name === root ? bareToken : name.slice(root.length + 1);
    if(value.includes(' ') || value.startsWith('{') || (value === bareToken && name !== root)) {
        throw new Error(`${name} cannot be written as a value of ${root}`);
    }
    const modifiers = [...meta.modifiers];
    const modifiersKey = [...modifiers].sort(compare).join(' ');
    if(!linesByRoot.has(root)) linesByRoot.set(root, new Map());
    const lines = linesByRoot.get(root);
    if(!lines.has(modifiersKey)) {
        lines.set(modifiersKey, { values: newSequence([]), modifiers: newSequence(modifiers) });
    }
    lines.get(modifiersKey).values.tokens.push(value);
}

function newSequence(tokens) {
    return { tokens, names: new Map() };
}

// The roots the record writes: every one, or beside another record only those whose classes differ from
// its, and the roots it lists that this theme lists nothing under.
const roots = [...linesByRoot.keys()].sort(compare);
let writtenRoots = roots;
let unlistedRoots = [];
let besideRecord;
if(besideArgument !== undefined) {
    besideRecord = locate(besideArgument);
    const besideText = NodeFileSystem.readFileSync(besideRecord.path, 'utf8');
    const besideEntryPoint = besideText.split('\n')[0].match(/ entry (.+)$/)?.[1];
    if(besideEntryPoint === undefined || /^# beside /m.test(besideText)) {
        throw new Error(`${besideRecord.recorded} is not a whole record naming its entry point on its first line`);
    }
    const besideSystem = (await loadDesignSystem(besideEntryPoint, resolveRootArgument)).designSystem;
    const besideLines = classLinesByRoot(besideSystem);
    const ownLines = classLinesByRoot(designSystem);
    writtenRoots = roots.filter((root) => besideLines.get(root)?.join('\n') !== ownLines.get(root).join('\n'));
    unlistedRoots = [...besideLines.keys()].filter((root) => !linesByRoot.has(root));
}

const sequences = [];
for(const root of writtenRoots) {
    for(const line of linesByRoot.get(root).values()) {
        sequences.push(line.values);
        if(line.modifiers.tokens.length > 0) sequences.push(line.modifiers);
    }
}

// The values a sequence still writes out, those no shared list has taken.
function remaining(sequence) {
    return sequence.tokens.filter((token) => !sequence.names.has(token));
}

function byteLength(tokens) {
    return tokens.reduce((total, token) => total + token.length + 1, 0);
}

// Each theme namespace's keys as upstream suggests them, a theme key spelled `2_5` read as `2.5`, by the
// sorted keys, so a shared list holding exactly one namespace's keys is named for it.
const namespaceByKeys = new Map();
const namespaces = new Set();
for(const [key] of designSystem.theme.entries()) {
    for(let dash = key.indexOf('-', 2); dash !== -1; dash = key.indexOf('-', dash + 1)) {
        namespaces.add(key.slice(0, dash));
    }
}
for(const namespace of [...namespaces].sort((left, right) => left.length - right.length || compare(left, right))) {
    const keys = designSystem.theme.keysInNamespaces([namespace]).map((key) => key.replace(/(\d+)_(\d+)/g, '$1.$2'));
    const sortedKeys = [...new Set(keys)].sort(compare).join(' ');
    if(keys.length >= minimumShared && !namespaceByKeys.has(sortedKeys)) namespaceByKeys.set(sortedKeys, namespace);
}

// Shared lists, chosen greedily: each round takes the list that saves the most bytes, until none saves
// minimumSaving. A theme namespace's keys are taken before anything else, so a root reads as drawing on
// `{--color}` rather than on a list that happens to hold the colors and a few literals besides; then any
// sequence's remaining values, or the values two sequences share.
const sharedLists = new Map();
for(;;) {
    const distinct = new Map();
    for(const sequence of sequences) {
        const tokens = remaining(sequence);
        if(tokens.length < minimumShared) continue;
        const key = [...tokens].sort(compare).join(' ');
        if(!distinct.has(key)) distinct.set(key, { tokens, set: new Set(tokens), count: 0 });
        distinct.get(key).count++;
    }
    const groups = [...distinct.values()];

    const namespaceCandidates = new Map();
    for(const sortedKeys of namespaceByKeys.keys()) {
        const keys = sortedKeys.split(' ');
        const holder = groups.find((group) => keys.every((key) => group.set.has(key)));
        if(holder !== undefined) {
            namespaceCandidates.set(
                sortedKeys,
                holder.tokens.filter((token) => keys.includes(token)),
            );
        }
    }
    let best = bestCandidate(namespaceCandidates, groups);
    if(best === undefined) {
        const candidates = new Map();
        for(let left = 0; left < groups.length; left++) {
            candidates.set([...groups[left].set].sort(compare).join(' '), groups[left].tokens);
            for(let right = left + 1; right < groups.length; right++) {
                const shared = groups[left].tokens.filter((token) => groups[right].set.has(token));
                if(shared.length < minimumShared) continue;
                const key = [...shared].sort(compare).join(' ');
                if(!candidates.has(key)) candidates.set(key, shared);
            }
        }
        best = bestCandidate(candidates, groups);
    }
    if(best === undefined) break;
    sharedLists.set(best.name, best.tokens);
    const members = new Set(best.tokens);
    for(const sequence of sequences) {
        const tokens = remaining(sequence);
        if(best.tokens.every((token) => tokens.includes(token))) {
            for(const token of tokens) if(members.has(token)) sequence.names.set(token, best.name);
        }
    }
}

// bestCandidate is the candidate list that saves the most bytes, at least minimumSaving, written once and named
// on each line holding all of it in place of its values, or undefined when none saves that much.
function bestCandidate(candidates, groups) {
    let best;
    for(const [key, tokens] of candidates) {
        let users = 0;
        for(const group of groups) {
            if(tokens.every((token) => group.set.has(token))) users += group.count;
        }
        const name = sharedListName(key, tokens);
        const saving = (users - 1) * byteLength(tokens) - users * (name.length + 1) - name.length - 4;
        if(saving >= minimumSaving && (best === undefined || saving > best.saving)) {
            best = { name, tokens, saving };
        }
    }
    return best;
}

// sharedListName is a list's name: the theme namespace whose keys it holds, or its first and last value, with
// a number after it when another list already has that name.
function sharedListName(sortedKey, tokens) {
    const base = namespaceByKeys.get(sortedKey) ?? `${tokens[0]}..${tokens[tokens.length - 1]}`;
    let name = `{${base}}`;
    for(let suffix = 2; sharedLists.has(name) && sharedLists.get(name).join(' ') !== tokens.join(' '); suffix++) {
        name = `{${base}_${suffix}}`;
    }
    return name;
}

// written is a sequence as its line writes it: each value no shared list took, and each shared list's name
// where its first value was.
function written(sequence) {
    const tokens = [];
    const namesWritten = new Set();
    for(const token of sequence.tokens) {
        const name = sequence.names.get(token);
        if(name === undefined) tokens.push(token);
        else if(!namesWritten.has(name)) {
            namesWritten.add(name);
            tokens.push(name);
        }
    }
    return tokens;
}

// wrapped is one line of the record, its tokens after the lead, carried onto indented lines past lineWidth.
function wrapped(lead, tokens) {
    const lines = [lead];
    for(const token of tokens) {
        const last = lines.length - 1;
        if(lines[last].length + 1 + token.length > lineWidth) {
            lines.push(`    ${token}`);
        }
        else {
            lines[last] += ` ${token}`;
        }
    }
    return lines.map((line) => `${line}\n`).join('');
}

let body = '';
for(const name of [...sharedLists.keys()].sort(compare)) {
    body += wrapped(`${name} =`, sharedLists.get(name));
}
if(sharedLists.size > 0) body += '\n';
for(const root of [...writtenRoots, ...unlistedRoots].sort(compare)) {
    if(!linesByRoot.has(root)) {
        body += `${root}: (unlisted)\n`;
        continue;
    }
    for(const line of linesByRoot.get(root).values()) {
        const values = written(line.values);
        const modifiers = written(line.modifiers);
        if(values.length === 1 && values[0] === bareToken && modifiers.length === 0) {
            body += `${root}\n`;
            continue;
        }
        body += wrapped(`${root}:`, modifiers.length === 0 ? values : [...values, '/', ...modifiers]);
    }
}
const besideName = besideRecord === undefined ? undefined : NodePath.basename(besideRecord.path);
const record =
    `# tailwind ${tailwindVersion} entry ${recordedEntryPoint}\n` +
    (besideName === undefined ? '' : `# beside ${besideName}\n`) +
    `# ${classList.length} classes under ${roots.length} roots, as class_list.mjs's header reads them` +
    (besideName === undefined
        ? '\n'
        : `: ${besideName}'s, but for the ${writtenRoots.length} roots below, which this theme lists ` +
          `differently, and the ${unlistedRoots.length} it lists nothing under\n`) +
    '\n' +
    body;

const output = locate(outputArgument);
const summary = `${classList.length} classes under ${roots.length} roots, ${record.length} bytes`;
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
