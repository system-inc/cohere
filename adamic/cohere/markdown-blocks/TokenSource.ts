// One owned, immutable tokenizer chunk stream.
// Dependencies - Types
import type { InputChunkInterface } from './InputChunks.ts';
export class TokenSource {
    readonly chunks: readonly InputChunkInterface[];
    constructor(chunks: readonly InputChunkInterface[]) {
        this.chunks = chunks;
    }
}
