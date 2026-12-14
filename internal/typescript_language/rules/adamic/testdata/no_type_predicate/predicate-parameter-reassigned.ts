// Adamic's reassigned parameter: the body tests the value it wrote, not the caller's argument.
function isText(value: unknown): value is string {
    value = String(value);
    return typeof value === 'string';
}
const input: unknown = 5;
if (isText(input)) {
    console.log(input.toUpperCase());
} else {
    console.log('not text');
}
