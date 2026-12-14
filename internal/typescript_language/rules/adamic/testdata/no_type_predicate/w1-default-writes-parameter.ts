// W1: another parameter's default rewrites the predicate parameter before the body tests it.
function isText(value: unknown, other = (value = 'a')): value is string {
    return typeof value === 'string';
}
const input: unknown = 5;
if (isText(input)) {
    console.log(input.toUpperCase());
} else {
    console.log('not text');
}
