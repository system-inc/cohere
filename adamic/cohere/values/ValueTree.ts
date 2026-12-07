/*
 * Part of the port of cohere's internal/format/css/values/nodes.go to Adamic 0.1: the tree a parse returns.
 * ValueNode.ts says what the port of that file is.
 */

// Dependencies - Types
import type { ValueNode } from './ValueNode.ts';

// A node with its children: the tree a parse returns.
export class ValueTree {
    readonly node: ValueNode;
    readonly nodes: readonly ValueTree[];

    constructor(node: ValueNode, nodes: readonly ValueTree[]) {
        this.node = node;
        this.nodes = nodes;
    }
}
