// Dependencies - Local Components
import { characterAt } from './ScalarText.ts';
export class BlockLine {
    indent: string;
    content: string;
    constructor(source: string) {
        let index = 0;
        while(characterAt(source, index) === ' ') index++;
        this.indent = source.slice(0, index);
        this.content = source.slice(index);
    }
}
