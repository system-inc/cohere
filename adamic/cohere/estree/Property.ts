// Dependencies - Types
import type { Value } from './Value.ts';
export class Property {
    readonly key: string;
    value: Value;
    constructor(key: string, value: Value) {
        this.key = key;
        this.value = value;
    }
}
