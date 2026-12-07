// Dependencies - Types
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { MessageTypePredicate } from './AdamicNoTypePredicateMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    // Every written type predicate reports; the driver only dispatches TypePredicate nodes here.
    visit(node: ParseNode, index: number): void {
        this.context.report(index, 'adamic/no-type-predicate', 'typePredicate', MessageTypePredicate, '', '', '');
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
