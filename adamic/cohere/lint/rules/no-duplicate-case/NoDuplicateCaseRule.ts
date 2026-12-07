// Dependencies - Third-party
import { panic } from 'adamic';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { DuplicateMessage } from './NoDuplicateCaseMessages.ts';

function duplicateCases(context: RuleContext, index: number): void {
    const seen = new Set<string>();
    for(const clause of context.node(index).children) {
        if(context.node(clause).kind !== 'CaseClause') {
            continue;
        }
        const expression = context.node(clause).children[0] ?? panic('case without expression');
        const signature = context.signature(expression);
        if(seen.has(signature)) {
            context.report(expression, 'no-duplicate-case', 'unexpected', DuplicateMessage, '', '', '');
        }
        seen.add(signature);
    }
}

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    visit(index: number): void {
        for(const child of this.context.node(index).children) {
            if(this.context.node(child).kind === 'CaseBlock') {
                duplicateCases(this.context, child);
            }
        }
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
