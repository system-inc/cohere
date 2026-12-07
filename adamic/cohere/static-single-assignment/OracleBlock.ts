/*
 * The driver's block (StaticSingleAssignmentDriver.ts says what the driver is): its instructions, the edges its terminal names,
 * and what the passes write onto it.
 */

// Dependencies - Types
import type {
    BlockIdType,
    EdgeType,
    EvaluationOrderType,
    PhiInterface,
    PlaceVisitorType,
} from './StaticSingleAssignment.ts';

// Dependencies - Local Components
import { type OracleInstruction, type OraclePlaceInterface, visitAll } from './OracleInstruction.ts';

export interface OracleEdgeInterface {
    readonly to: BlockIdType;
    readonly kind: EdgeType;
}

export class OracleBlock {
    readonly id: BlockIdType;
    readonly instructions: OracleInstruction[] = [];
    readonly edges: OracleEdgeInterface[] = [];
    returns = false;
    predecessors: readonly BlockIdType[] = [];
    phis: readonly PhiInterface<OraclePlaceInterface>[] = [];
    terminalUses: OraclePlaceInterface[] = [];
    terminalDefines: OraclePlaceInterface[] = [];
    terminalOrder: EvaluationOrderType = 0;
    readonly placeholder: boolean;

    constructor(id: BlockIdType, placeholder: boolean) {
        this.id = id;
        this.placeholder = placeholder;
    }

    setPredecessors(predecessors: readonly BlockIdType[]): void {
        this.predecessors = predecessors;
    }

    setPhis(phis: readonly PhiInterface<OraclePlaceInterface>[]): void {
        this.phis = phis;
    }

    setTerminalOrder(order: EvaluationOrderType): void {
        this.terminalOrder = order;
    }

    // visitTerminalPlaces visits its terminal's uses, then its defines, and keeps what each visit returns.
    visitTerminalPlaces(visit: PlaceVisitorType<OraclePlaceInterface>): void {
        this.terminalUses = visitAll(this.terminalUses, 'Use', visit);
        this.terminalDefines = visitAll(this.terminalDefines, 'Define', visit);
    }
}
