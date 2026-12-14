// W4: a direct eval assigns the parameter, even in strict code.
function isText(value: unknown): value is string {
    eval("value = 'text'");
    return typeof value === 'string';
}
const input: unknown = 5;
if (isText(input)) {
    console.log(input.toUpperCase());
} else {
    console.log('not text');
}
