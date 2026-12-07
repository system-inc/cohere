// Dependencies - Types
import type { Binding } from './Binding.ts';
export class Scope {
    readonly container: number;
    readonly bindings: Binding[];
    constructor(container: number, bindings: Binding[]) {
        this.container = container;
        this.bindings = bindings;
    }
}
