// A same-file function whose one body never returns ends the path as a throw does.
function fail(message: string): never {
    throw new Error(message);
}
function assertText(value: unknown): asserts value is string {
    if (typeof value !== 'string') {
        fail('not text');
    }
}
const input: unknown = 'text';
assertText(input);
console.log(input.toUpperCase());
