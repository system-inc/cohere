// The task's repro: an asserts condition whose body throws when the condition is false.
function check(condition: boolean): asserts condition {
    if (!condition) {
        throw new Error('no');
    }
}
const ready: boolean = 1 < 2;
check(ready);
console.log('checked');
