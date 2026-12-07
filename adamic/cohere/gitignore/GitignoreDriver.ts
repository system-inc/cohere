/*
 * The port's driver: it reads the cases file named by its one argument (Cases.ts says the format), decides
 * every query of every tree and every pattern list in it, and matches every glob, in the words git
 * check-ignore --verbose --non-matching uses, so its output can be held byte for byte to Go cohere's and
 * to git's. Each answer line is `<ignored> <file>:<line>:<pattern><TAB><path>`, with `::` for a path no
 * rule decided, and `<ignored>` 1 or 0. A tree's answers open with `index<TAB><file><TAB><fallback>`, the
 * index its matcher read or looked for and why it read no tracked path from it, empty when it did. Each
 * digest is `digest <n> <hexadecimal sum>`, the sum SecureHashAlgorithm.ts gives, which Go's crypto/sha1 and
 * crypto/sha256 are held to on short messages before an index's checksum leans on them.
 *
 * 	node oracle/node.mjs adamic/cohere/gitignore/GitignoreDriver.ts adamic/cohere/gitignore/SampleCases.txt
 */

// Dependencies - Third-party
import { panic, programArguments, readTextFile, utf8At, utf8Length } from 'adamic';

// Dependencies - Types
import type { ResultType } from './Gitignore.ts';
import type { VerdictType } from './Source.ts';

// Dependencies - Local Components
import { parseCases, type TreeCaseInterface } from './Cases.ts';
import { compileGlob } from './Glob.ts';
import { type Matcher, newMatcher } from './Matcher.ts';
import { dir } from './Path.ts';
import { compilePatterns } from './Patterns.ts';
import { sha1Sum, sha256Sum } from './SecureHashAlgorithm.ts';

// verdictLine is a verdict in check-ignore's verbose words, without the path.
function verdictLine(verdict: VerdictType): string {
    const [ignored, source] = verdict;
    return `${ignored ? '1' : '0'} ${source.isZero() ? '::' : source.toString()}`;
}

// shown is a message as the test's Go side shows Go cohere's, with the tree's place on the disk written as
// the root the case gives it, wherever the message names it.
function shown(message: string, tree: TreeCaseInterface): string {
    return message.split(tree.disk).join(tree.root);
}

// scopeFor is the matcher for directory, as a walk has it: entered from the nearest directory above it
// that was entered before. The walk keeps each one for the next path there, and the root's always.
function scopeFor(scopes: ReadonlyMap<string, Matcher>, directory: string): ResultType<Matcher> {
    let ancestor = directory;
    let entered = scopes.get(ancestor);
    while(entered === undefined) {
        const parent = dir(ancestor);
        ancestor = parent === '.' ? '' : parent;
        entered = scopes.get(ancestor);
    }
    if(ancestor === directory) {
        return { kind: 'Ok', value: entered };
    }
    return entered.enter(directory);
}

const casesPath = programArguments()[0] ?? panic('usage: main.ts <cases file>');
const read = readTextFile(casesPath);
if(read.kind === 'Error') {
    panic(read.message);
}
const asked = parseCases(read.text);

for(const tree of asked.trees) {
    console.log(`tree ${tree.name}`);
    const created = newMatcher({ root: tree.root, disk: tree.disk, entries: tree.entries });
    if(created.kind === 'Error') {
        console.log(`error ${shown(created.error.message, tree)}`);
        continue;
    }
    // The index the matcher read or looked for, and why it read no tracked path from it, '' when it did.
    console.log(`index\t${shown(created.value.indexFile(), tree)}\t${shown(created.value.indexFallback(), tree)}`);
    for(const query of tree.queries) {
        const answer = created.value.ignoredPath(query.path, query.isDirectory);
        if(answer.kind === 'Error') {
            console.log(
                `error ${shown(answer.error.message, tree)}${answer.error.nestedRepository ? ' (nested repository)' : ''}`,
            );
            continue;
        }
        console.log(`${verdictLine(answer.value)}\t${query.path}`);
    }

    // The same paths again, as cohere's walk asks them: each through the matcher of its own directory,
    // entered from the nearest one entered before, with whether that directory is itself excluded.
    console.log(`walk ${tree.name}`);
    const scopes = new Map<string, Matcher>([['', created.value]]);
    for(const query of tree.queries) {
        const parent = dir(query.path);
        const directory = parent === '.' ? '' : parent;
        const scope = scopeFor(scopes, directory);
        if(scope.kind === 'Error') {
            console.log(
                `error ${shown(scope.error.message, tree)}${scope.error.nestedRepository ? ' (nested repository)' : ''}`,
            );
            continue;
        }
        scopes.set(directory, scope.value);
        const excluded = scope.value.excluded();
        console.log(
            `${verdictLine(scope.value.ignored(query.path, query.isDirectory))}\t${query.path}\t${verdictLine(excluded)}`,
        );
    }
}

for(const patternsCase of asked.patterns) {
    console.log(`patterns ${patternsCase.name}`);
    const compiled = compilePatterns(patternsCase.lines, patternsCase.name);
    if(compiled.kind === 'Error') {
        console.log(`error ${compiled.error.message}`);
        continue;
    }
    for(const query of patternsCase.queries) {
        console.log(`${verdictLine(compiled.value.ignored(query.path, query.isDirectory))}\t${query.path}`);
    }
}

for(let index = 0; index < asked.globs.length; index++) {
    const globCase = asked.globs[index];
    if(globCase !== undefined) {
        const matched = compileGlob(globCase.pattern, globCase.path).matches(globCase.text, globCase.path);
        console.log(`glob ${index} ${matched ? '1' : '0'}`);
    }
}

// hexadecimal is a sum as Go's %x writes it.
function hexadecimal(sum: Uint8Array): string {
    let written = '';
    for(const value of sum) {
        written += `${'0123456789abcdef'[value >> 4] ?? ''}${'0123456789abcdef'[value & 0xf] ?? ''}`;
    }
    return written;
}

for(let index = 0; index < asked.digests.length; index++) {
    const digestCase = asked.digests[index];
    if(digestCase !== undefined) {
        const message = new Uint8Array(utf8Length(digestCase.text));
        for(let offset = 0; offset < message.length; offset++) {
            message[offset] = utf8At(digestCase.text, offset);
        }
        const sum = digestCase.sha256 ? sha256Sum(message, message.length) : sha1Sum(message, message.length);
        console.log(`digest ${index} ${hexadecimal(sum)}`);
    }
}
