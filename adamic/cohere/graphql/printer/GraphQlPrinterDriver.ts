// Format one file to stdout. --cases reads the escaped batch protocol used by the corpus test.
// Dependencies - Third-party
import { panic, programArguments, readTextFile } from 'adamic';

// Dependencies - Local Components
import { Defaults, type SettingsOptions } from './Documents.ts';
import { format } from './Printer.ts';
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
const mode = commandArguments[2] ?? 'defaults';
const settings: SettingsOptions = {
    printWidth: mode === 'narrow' ? 80 : 120,
    tabWidth: mode === 'narrow' ? 2 : 4,
    useTabs: mode === 'tabs',
    bracketSpacing: mode !== 'tight',
};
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
        const text = unescaped(line.slice(1));
        const result = format(text, settings);
        console.log(result.kind === 'Ok' ? `ok\t${escaped(result.text)}` : `error\t${escaped(result.message)}`);
    }
}
else {
    const result = format(read.text, Defaults);
    if(result.kind === 'Error') panic(result.message);
    console.log(result.text.slice(0, -1));
}
