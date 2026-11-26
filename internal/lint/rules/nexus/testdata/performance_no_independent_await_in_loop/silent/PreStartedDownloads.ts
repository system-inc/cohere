// Drain a completion queue whose downloads all started before the loop. Awaiting each promise in
// turn holds up no work, because the work is already running, so Promise.all would change only the
// spelling. Silent because every await's operand is the loop's own item.
interface CompletionQueueInterface<ValueType> {
    add(promise: Promise<ValueType>): void;
    next(): Promise<ValueType>;
}
declare function createCompletionQueue<ValueType>(): CompletionQueueInterface<ValueType>;

export async function drainDownloads(): Promise<number[]> {
    const queue = createCompletionQueue<number>();
    const results: number[] = [];

    for(let size = 1; size <= 5; size++) {
        queue.add(Promise.resolve(size));
    }

    const nextPromises = [];
    for(let slot = 0; slot < 5; slot++) {
        nextPromises.push(queue.next());
    }

    for(const promise of nextPromises) {
        const size = await promise;
        results.push(size);
    }

    return results.sort();
}
