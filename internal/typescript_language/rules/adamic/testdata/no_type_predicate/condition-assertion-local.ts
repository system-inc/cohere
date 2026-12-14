// An asserts condition over unknown, proven by truthiness through a local the body binds and tests.
function assertPresent(value: unknown): asserts value {
    const missing = !value;
    if (missing) {
        throw new Error('missing');
    }
}
const input: string = 'text';
assertPresent(input);
console.log(input);
