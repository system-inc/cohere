/*
 * Prove the readings populations the Go side built, then answer their union: Tailwind's reading,
 * `{order, count}`, for every class.
 *
 * generate_readings builds each population in Go, from collapse's class list and parser, and hands them
 * here with the root and shape lists they were built from. This file builds each one again from
 * Tailwind's own `getClassList()` and `parseCandidate()`, as the generators that once recorded them did,
 * and the corpus from the tree generate_class_order once scanned, and refuses to answer unless every one,
 * and their union, is the Go side's class for class and in order. So the question asked of Tailwind is
 * never smaller than the one the tests ask (#1mcvp3r).
 *
 * Usage (generate_readings runs it; it is not meant to be run by hand):
 *
 *   node internal/typescript_language/rules/tailwind/tools/generate_readings/readings.mjs <request.json> --resolve-root <dir>
 *
 * Writes `{tailwindVersion, entryPoint, readings, answers}` to stdout: the distinct readings, and each
 * class's index into them, or -1 for a class Tailwind compiles to nothing.
 */

import * as NodeFileSystem from 'node:fs';
import * as NodePath from 'node:path';
import { loadDesignSystem, parseCandidate, readingOf } from '../generate_descriptors/loader.mjs';

const requestArgument = process.argv[2];
const resolveRootFlagIndex = process.argv.indexOf('--resolve-root');
if(!requestArgument || resolveRootFlagIndex < 0) {
    process.stderr.write('usage: readings.mjs <request.json> --resolve-root <dir>\n');
    process.exit(2);
}
const request = JSON.parse(NodeFileSystem.readFileSync(requestArgument, 'utf8'));
const { designSystem, tailwindVersion, recordedEntryPoint } = await loadDesignSystem(
    request.entryPoint,
    process.argv[resolveRootFlagIndex + 1],
);

// The class list as Tailwind returns it: each entry's name and the modifiers it is offered with.
const classList = designSystem.getClassList().map((entry) => ({
    name: Array.isArray(entry) ? entry[0] : entry,
    modifiers: Array.isArray(entry) && Array.isArray(entry[1]?.modifiers) ? entry[1].modifiers : [],
}));

function functionalRoot(className) {
    const candidate = parseCandidate(designSystem, className);
    return candidate?.kind === 'functional' && candidate.root ? candidate.root : null;
}

// The class-order differential's registry: each class, then a probe per modifier axis.
function registryPopulation() {
    const classes = new Set();
    for(const entry of classList) {
        classes.add(entry.name);
        if(entry.modifiers.length === 0) continue;
        classes.add(entry.name + '/50');
        classes.add(entry.name + '/[var(--a)]');
        const themed = entry.modifiers.find((modifier) => typeof modifier === 'string' && !/^\d+$/.test(modifier));
        if(themed !== undefined) classes.add(entry.name + '/' + themed);
    }
    return [...classes];
}

// The descriptor lookup's population, before the old generator reduced it by reading.
function descriptorPopulation(shapes) {
    const classes = new Set();
    const modifierClasses = [];
    for(const entry of classList) {
        classes.add(entry.name);
        for(const modifier of entry.modifiers) modifierClasses.push(entry.name + '/' + modifier);
    }
    for(let index = 0; index < modifierClasses.length; index += shapes.modifierStride) {
        classes.add(modifierClasses[index]);
    }
    const roots = new Set();
    for(const className of classes) {
        for(const probe of [className, className + '-4']) {
            const root = functionalRoot(probe);
            if(root !== null) roots.add(root);
        }
    }
    for(const root of roots) {
        for(const shape of shapes.arbitrary) classes.add(root + '-' + shape);
        for(const shape of shapes.bare) classes.add(root + '-' + shape);
        classes.add(root);
        classes.add(root + '/50');
    }
    for(const property of shapes.properties) classes.add(property);
    return [...classes].sort();
}

// One wave: each root's registry classes, then the root with each suffix, then the negatives.
function wavePopulation(wave) {
    const registryByRoot = new Map();
    for(const entry of classList) {
        const root = functionalRoot(entry.name);
        if(root === null || !wave.roots.includes(root)) continue;
        const list = registryByRoot.get(root) ?? [];
        list.push(entry.name);
        registryByRoot.set(root, list);
    }
    const cases = [];
    for(const root of wave.roots) {
        const names = new Set(registryByRoot.get(root) ?? []);
        for(const suffix of wave.suffixes) names.add(root + suffix);
        for(const negative of wave.negatives) names.add('-' + root + negative);
        for(const className of names) cases.push({ root, className });
    }
    return cases;
}

// A repository's corpus: every distinct class a `className="..."` attribute writes in the tree's `.tsx`
// and `.ts` files, scanned as generate_class_order's enumerate.mjs and generate_descriptors' extract.mjs
// scan, eight directories deep, skipping `.` names and `node_modules`.
function corpusPopulation(corpusRoot) {
    const classes = new Set();
    function scanDirectory(directory, depth) {
        if(depth > 8) return;
        for(const entry of NodeFileSystem.readdirSync(directory, { withFileTypes: true })) {
            if(entry.name.startsWith('.') || entry.name === 'node_modules') continue;
            const fullPath = NodePath.join(directory, entry.name);
            if(entry.isDirectory()) {
                scanDirectory(fullPath, depth + 1);
                continue;
            }
            if(!entry.name.endsWith('.tsx') && !entry.name.endsWith('.ts')) continue;
            const contents = NodeFileSystem.readFileSync(fullPath, 'utf8');
            for(const match of contents.matchAll(/className="([^"]*)"/g)) {
                for(const className of match[1].split(/\s+/)) {
                    if(className.length > 0) classes.add(className);
                }
            }
        }
    }
    scanDirectory(NodePath.resolve(corpusRoot), 0);
    return [...classes].sort();
}

function refuseUnlessEqual(name, built, given) {
    const key = (value) => (typeof value === 'string' ? value : value.root + ' ' + value.className);
    const length = Math.max(built.length, given.length);
    for(let index = 0; index < length; index++) {
        if(index >= built.length || index >= given.length || key(built[index]) !== key(given[index])) {
            process.stderr.write(
                `readings.mjs: the ${name} population differs at ${index} of ${built.length} from Tailwind and ` +
                    `${given.length} from Go: Tailwind builds ${JSON.stringify(built[index])} and Go ` +
                    `${JSON.stringify(given[index])}\n`,
            );
            process.exit(3);
        }
    }
}

const union = new Set();
for(const name of request.populationNames) {
    const given = request.populations[name];
    if(given === undefined) continue;
    let built;
    if(name === 'registry') built = registryPopulation();
    else if(name === 'descriptor') built = descriptorPopulation(request.descriptorShapes);
    else if(name === 'corpus') built = corpusPopulation(request.corpusRoot);
    else {
        const wave = request.waves.find((candidate) => candidate.name === name);
        if(!wave) {
            process.stderr.write(`readings.mjs: no population is named ${name}\n`);
            process.exit(3);
        }
        built = wavePopulation(wave);
    }
    refuseUnlessEqual(name, built, given);
    for(const entry of built) union.add(typeof entry === 'string' ? entry : entry.className);
    process.stderr.write(`readings.mjs: ${name}: ${built.length} classes, the same as Go's\n`);
}
refuseUnlessEqual('union', [...union], request.union);

// The answers, interned: a reading is an index into the distinct ones, and a class Tailwind compiles to
// nothing is -1, a value in the same column rather than an absence.
const readingIndex = new Map();
const readings = [];
const answers = [];
for(const className of request.union) {
    const reading = readingOf(designSystem, className);
    if(reading === null) {
        answers.push(-1);
        continue;
    }
    const key = `[${reading.order.join(',')}]#${reading.count}`;
    let index = readingIndex.get(key);
    if(index === undefined) {
        index = readings.length;
        readings.push({ order: reading.order, count: reading.count });
        readingIndex.set(key, index);
    }
    answers.push(index);
}

process.stdout.write(JSON.stringify({ tailwindVersion, entryPoint: recordedEntryPoint, readings, answers }) + '\n');
