// Adamic's runtime switch: the assertion holds only while enabled is true.
function check(condition: boolean, enabled: boolean): asserts condition {
    if (enabled && !condition) {
        throw new Error('no');
    }
}
const ready: boolean = 2 < 1;
check(ready, false);
console.log(String(ready));
