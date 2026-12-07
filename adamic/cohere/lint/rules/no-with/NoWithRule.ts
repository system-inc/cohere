// Dependencies - Types
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { MessageWith } from './NoWithMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    visit(node: ParseNode, index: number): void {
        // Upstream underlines the `with` keyword alone, not the statement up to node.end.
        const start = this.context.start(index);
        this.context.reportRange(start, start + 4, 'no-with', 'noWith', MessageWith);
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
