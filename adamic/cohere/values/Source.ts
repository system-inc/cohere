/*
 * Part of the port of cohere's internal/format/css/values/nodes.go to Adamic 0.1: a node's source range.
 * ValueNode.ts says what the port of that file is.
 */

// Dependencies - Types
import type { Position } from './Position.ts';

// nodes.go: source, { start, end }.
export class Source {
    readonly start: Position;
    readonly end: Position;

    constructor(start: Position, end: Position) {
        this.start = start;
        this.end = end;
    }
}
