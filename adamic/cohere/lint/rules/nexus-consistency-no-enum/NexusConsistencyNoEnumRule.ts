// Dependencies - Types
import type { ParseNode } from '../../../../typescript/parser/ParseNode.ts';

// Dependencies - Context
import type { RuleContext } from '../../RuleContext.ts';

// Dependencies - Local Components
import { MessageNoEnum } from './NexusConsistencyNoEnumMessages.ts';

export class Rule {
    readonly context: RuleContext;
    constructor(context: RuleContext) {
        this.context = context;
    }
    // The finding is the enum's name, or the whole declaration when it has none.
    visit(node: ParseNode, index: number): void {
        const name = this.context.name(index);
        this.context.report(name < 0 ? index : name, 'nexus/consistency-no-enum', 'noEnum', MessageNoEnum, '', '', '');
    }
}

export function create(context: RuleContext): Rule {
    return new Rule(context);
}
