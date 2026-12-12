// A shipment ledger batches its writes and, once they commit, runs the callbacks registered for
// success in the order they were registered, each finishing before the next starts, so a throw
// stops the ones after it. Silent because the loop's only await calls its own element: each is
// code the ledger was handed, and nothing here shows one is free of what an earlier one did.
export class ShipmentLedgerBatch {
    private readonly successCallbacks: (() => Promise<void>)[] = [];

    onSuccess(callback: () => Promise<void>): void {
        this.successCallbacks.push(callback);
    }

    async succeed(): Promise<void> {
        for(const callback of this.successCallbacks) {
            await callback();
        }
    }
}
