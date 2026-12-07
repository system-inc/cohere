// Format one file to stdout. --cases reads the escaped batch protocol used by the corpus test.
// Dependencies - Third-party
import { panic, programArguments, readTextFile } from 'adamic';

// Dependencies - Local Components
import { format } from './Formatter.ts';
export function escaped(text: string): string {
    let result = text;
    if(result.includes('\\')) {
        result = result.split('\\').join('\\\\');
    }
    if(result.includes('\n')) {
        result = result.split('\n').join('\\n');
    }
    if(result.includes('\r')) {
        result = result.split('\r').join('\\r');
    }
    if(result.includes('\t')) {
        result = result.split('\t').join('\\t');
    }
    return result;
}
function unescaped(text: string): string {
    if(!text.includes('\\')) {
        return text;
    }
    const pieces = text.split('\\');
    const parts: string[] = [pieces[0] ?? ''];
    for(let index = 1; index < pieces.length; index++) {
        const piece = pieces[index] ?? '';
        if(piece === '') {
            parts.push('\\');
            index++;
            parts.push(pieces[index] ?? '');
            continue;
        }
        const character = piece.slice(0, 1);
        parts.push(character === 'n' ? '\n' : character === 'r' ? '\r' : character === 't' ? '\t' : character);
        parts.push(piece.slice(1));
    }
    return parts.join('');
}
const commandArguments = programArguments();
const batch = commandArguments[0] === '--cases';
const path = commandArguments[batch ? 1 : 0] ?? panic('usage: main.ts <file> | --cases <cases>');
const read = readTextFile(path);
if(read.kind === 'Error') {
    panic(read.message);
}
if(batch) {
    for(const line of read.text.split('\n')) {
        if(line === '') {
            continue;
        }
        const tab = line.indexOf('\t');
        const name = line.slice(0, tab);
        const text = unescaped(line.slice(tab + 1));
        try {
            console.log(`ok\t${escaped(format(name, text))}`);
        }
        catch(error) {
            console.log(`error\t${escaped(error instanceof Error ? error.message : '?')}`);
        }
    }
}
else {
    try {
        console.log(format(path, read.text).slice(0, -1));
    }
    catch(error) {
        panic(error instanceof Error ? error.message : '?');
    }
}
