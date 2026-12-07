// printMdast's shouldRemainTheSameContent branch, with preserved prose.
// Dependencies - Third-party
import { panic } from 'adamic';

// Dependencies - Types
import type { DocumentArena } from './DocumentArena.ts';

// Dependencies - Local Components
import { splitText } from './TextSplitter.ts';
export function printPreservedLabel(arena: DocumentArena, source: string): number {
    const parts: number[] = [arena.text('')];
    for(const token of splitText(source)) {
        if(token.type === 'whitespace' && token.value === '\n') {
            parts.push(arena.hardline());
            parts.push(arena.text(''));
        }
        else {
            const value = token.type === 'word' ? token.value : token.value === ' ' ? ' ' : '';
            const last = parts.length - 1;
            parts[last] = arena.concat([parts[last] ?? panic('reference label part'), arena.text(value)]);
        }
    }
    return arena.add('f', '', 0, parts);
}
