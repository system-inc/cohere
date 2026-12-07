import type { RuleContext } from '../../RuleContext.ts';
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';
import { messageContinue } from './NoContinueMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    // Every `continue` reports, so the node needs no test beyond the kind the driver dispatched on.
    visit(node: ParseNode, index: number): void {
        this.context.reportRange(this.context.start(index), node.end, 'no-continue', 'unexpected', messageContinue);
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
