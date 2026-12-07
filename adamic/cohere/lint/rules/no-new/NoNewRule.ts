// Dependencies - Types
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { MessageNew } from './NoNewMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    visit(node: ParseNode, index: number): void {
        const expression = node.children[0] ?? -1;
        // Our tree keeps the parentheses ESTree discards, so `(new Date());` is seen through them, as upstream does.
        if(expression >= 0 && this.context.node(this.context.unwrap(expression)).kind === 'NewExpression') {
            this.context.report(index, 'no-new', 'noNewStatement', MessageNew, '', '', '');
        }
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
