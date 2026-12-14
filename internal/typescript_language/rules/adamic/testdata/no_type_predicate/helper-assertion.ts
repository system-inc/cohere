// An assertion proven through a helper whose own body proves it, which only the cell verifier reads.
function isText(value: unknown): value is string {
    return typeof value === 'string';
}
function assertText(value: unknown): asserts value is string {
    if (!isText(value)) {
        throw new Error('not text');
    }
}
const input: unknown = 'text';
assertText(input);
console.log(input.toUpperCase());
