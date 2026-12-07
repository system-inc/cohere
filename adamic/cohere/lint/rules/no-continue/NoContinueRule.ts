// Dependencies - Types
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { MessageContinue } from './NoContinueMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    // Every `continue` reports, so the node needs no test beyond the kind the driver dispatched on.
    visit(node: ParseNode, index: number): void {
        this.context.reportRange(this.context.start(index), node.end, 'no-continue', 'unexpected', MessageContinue);
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
