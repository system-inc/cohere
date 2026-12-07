// Dependencies - Types
import type { Token } from './ConcreteSyntaxTree.ts';

// Dependencies - Local Components
import { ComposeError } from './ComposeError.ts';
export class ScalarResolution {
    value = '';
    type = '';
    comment = '';
    range: number[] = [];
    errors: ComposeError[] = [];
    error(offset: number, code: string, message: string): void {
        this.errors.push(new ComposeError(offset, offset + 1, code, message));
    }
    tokenError(token: Token, code: string, message: string): void {
        this.errors.push(new ComposeError(token.offset, token.offset + token.source.length, code, message));
    }
}
