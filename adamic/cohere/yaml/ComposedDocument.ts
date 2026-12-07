// Dependencies - Types
import type { ComposeError } from './ComposeError.ts';
import type { Directives } from './Directives.ts';

// Dependencies - Local Components
import { ScalarResolution } from './ScalarResolution.ts';
export class ComposedDocument {
    directives: Directives;
    contents = -1;
    range: number[] = [];
    comment = '';
    commentBefore = '';
    diagnostics = new ScalarResolution();
    warnings: ComposeError[] = [];
    constructor(directives: Directives) {
        this.directives = directives;
    }
}
