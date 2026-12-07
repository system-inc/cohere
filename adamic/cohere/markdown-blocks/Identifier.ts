// Go's simple Unicode case mapping differs from JavaScript's full casing.
// Dependencies - Third-party
import { panic } from 'adamic';

// Dependencies - Local Components
import { IdentifierCaseKeys } from './IdentifierCaseKeys.ts';
import { IdentifierCaseValues } from './IdentifierCaseValues.ts';
export function identifier(source: string): string {
    const output: string[] = [];
    let space = false;
    for(const character of source) {
        const code = character.codePointAt(0) ?? panic('identifier character');
        if(code === 9 || code === 10 || code === 13 || code === 32) {
            space = output.length > 0;
            continue;
        }
        if(space) output.push(' ');
        space = false;
        let low = 0;
        let high = IdentifierCaseKeys.length;
        while(low < high) {
            const middle = Math.floor((low + high) / 2);
            if((IdentifierCaseKeys[middle] ?? panic('identifier case key')) < code) low = middle + 1;
            else high = middle;
        }
        output.push(
            IdentifierCaseKeys[low] === code
                ? String.fromCodePoint(IdentifierCaseValues[low] ?? panic('identifier case value'))
                : character,
        );
    }
    return output.join('');
}
