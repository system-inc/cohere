import type { RuleContext } from '../../RuleContext.ts';
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';
import { messageTypePredicate } from './AdamicNoTypePredicateMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    // Every written type predicate reports; the driver only dispatches TypePredicate nodes here.
    visit(node: ParseNode, index: number): void {
        this.context.report(index, 'adamic/no-type-predicate', 'typePredicate', messageTypePredicate, '', '', '');
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
