// cohere/internal/format/doc/width.go, using the same captured Unicode tables and emoji RE2 programs.
// Dependencies - Third-party
import { panic } from 'adamic';

// Dependencies - Local Components
import { Emoji, EmojiStart, Narrow, NarrowStart, WideRanges } from './StringWidthTables.ts';
function mapped(code: number): number {
    return code >= 0xd800 && code <= 0xdfff ? 0x100000 + code - 0xd800 : code;
}
// Ordered alternatives match RE2's leftmost-first choice. The patterns have no capturing effects.
function match(program: readonly (readonly number[])[], instruction: number, text: string, position: number): number {
    const row = program[instruction] ?? panic('missing width instruction');
    const operation = row[0] ?? panic('missing width operation');
    const out = row[1] ?? panic('missing width successor');
    const argument = row[2] ?? panic('missing width argument');
    if(operation === 0 || operation === 1) {
        const first = match(program, out, text, position);
        return first >= 0 ? first : match(program, argument, text, position);
    }
    if(operation === 2 || operation === 6) {
        return match(program, out, text, position);
    }
    if(operation === 3) {
        if((argument & 4) !== 0 && position !== 0) {
            return -1;
        }
        if((argument & 8) !== 0 && position !== text.length) {
            return -1;
        }
        return match(program, out, text, position);
    }
    if(operation === 4) {
        return position;
    }
    if(operation === 5 || position >= text.length) {
        return -1;
    }
    const code = mapped(text.charCodeAt(position));
    let accepted = operation === 9 || (operation === 10 && code !== 10);
    if(row.length === 4) {
        accepted = code === row[3];
    }
    else {
        for(let index = 3; index + 1 < row.length; index += 2) {
            if(
                code >= (row[index] ?? panic('missing rune start')) &&
                code <= (row[index + 1] ?? panic('missing rune end'))
            ) {
                accepted = true;
                break;
            }
        }
    }
    return accepted ? match(program, out, text, position + 1) : -1;
}
function wide(code: number): boolean {
    let left = 0;
    let right = WideRanges.length;
    while(left < right) {
        const middle = Math.floor((left + right) / 2);
        const range = WideRanges[middle] ?? panic('missing wide range');
        if((range[1] ?? panic('missing wide end')) < code) {
            left = middle + 1;
        }
        else {
            right = middle;
        }
    }
    const range = WideRanges[left];
    return range !== undefined && (range[0] ?? panic('missing wide start')) <= code;
}
export function stringWidth(text: string): number {
    let ascii = true;
    for(let index = 0; index < text.length; index++) {
        const code = text.charCodeAt(index);
        if(code < 32 || code > 127) {
            ascii = false;
            break;
        }
    }
    if(ascii) {
        return text.length;
    }
    let width = 0;
    for(let index = 0; index < text.length;) {
        const end = match(Emoji, EmojiStart, text, index);
        if(end > index) {
            const found = text.slice(index, end);
            width += match(Narrow, NarrowStart, found, 0) === found.length ? 1 : 2;
            index = end;
            continue;
        }
        const code = text.codePointAt(index) ?? panic('missing width point');
        index += code > 0xffff ? 2 : 1;
        if(
            code <= 31 ||
            (code >= 127 && code <= 159) ||
            (code >= 0x300 && code <= 0x36f) ||
            (code >= 0xfe00 && code <= 0xfe0f)
        ) {
            continue;
        }
        width += wide(code) ? 2 : 1;
    }
    return width;
}
