// Leading triple-slash pragmas follow typescript-go, including incomplete attributes.
// Dependencies - Third-party
import { utf8Length } from 'adamic';

// Dependencies - Types
import type { Arena } from './Arena.ts';

// Dependencies - Local Components
import { Scanner } from '../../typescript/scanner/Scanner.ts';
function blanks(text: string, start: number): number {
    let position = start;
    while(position < text.length && [' ', '\t'].includes(text.slice(position, position + 1))) {
        position++;
    }
    return position;
}
function nameEnd(text: string, start: number): number {
    let position = start;
    while(position < text.length) {
        const code = text.charCodeAt(position);
        if(!((code >= 65 && code <= 90) || (code >= 97 && code <= 122) || code === 45)) {
            break;
        }
        position++;
    }
    return position;
}
export function referenceError(text: string, arena: Arena, comments: readonly number[]): string {
    const scanner = new Scanner(text);
    scanner.scan();
    const firstToken = utf8Length(text.slice(0, scanner.start));
    for(const id of comments) {
        const comment = arena.node(id);
        if(comment.type !== 'Line' || comment.end > firstToken) {
            continue;
        }
        const value = comment.string('value');
        if(!value.startsWith('/')) {
            continue;
        }
        let position = blanks(value, 1);
        if(value.slice(position, position + 1) !== '<') {
            continue;
        }
        position++;
        const tagEnd = nameEnd(value, position);
        if(value.slice(position, tagEnd).toLowerCase() !== 'reference') {
            continue;
        }
        position = tagEnd;
        const attributes = new Map<string, string>();
        while(true) {
            position = blanks(value, position);
            if(value.slice(position, position + 2) === '/>') {
                break;
            }
            const end = nameEnd(value, position);
            if(end === position) {
                break;
            }
            const name = value.slice(position, end).toLowerCase();
            position = blanks(value, end);
            if(value.slice(position, position + 1) !== '=') {
                break;
            }
            position = blanks(value, position + 1);
            const quote = value.slice(position, position + 1);
            if(quote !== "'" && quote !== '"') {
                break;
            }
            const close = value.indexOf(quote, position + 1);
            if(close < 0) {
                break;
            }
            attributes.set(name, value.slice(position + 1, close));
            position = close + 1;
        }
        if(attributes.get('no-default-lib') === 'true') {
            continue;
        }
        if(attributes.has('types')) {
            const mode = attributes.get('resolution-mode');
            if(mode !== undefined && mode !== 'import' && mode !== 'require') {
                return 'invalid reference resolution mode';
            }
        }
        else if(!attributes.has('lib') && !attributes.has('path')) {
            return 'invalid reference directive syntax';
        }
    }
    return '';
}
