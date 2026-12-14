// The nexus shape: the condition is handed to a helper, and the body tests what the helper returned.
function failed(condition: boolean): string | undefined {
    return condition ? undefined : 'failed';
}
function check(condition: boolean): asserts condition {
    const failure = failed(condition);
    if (failure !== undefined) {
        throw new Error(failure);
    }
}
const ready: boolean = 1 < 2;
check(ready);
console.log('checked');
