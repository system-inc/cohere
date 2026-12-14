// The type literal's member claims nothing of its own. The object literal's method claims `value is string`, and
// its body hands the test to a boolean function, which proves nothing.
type Reader = { isText(value: unknown): value is string };
function looksLikeText(value: unknown): boolean {
    return typeof value === 'string' && value.length > 0;
}
const reader: Reader = {
    isText(value: unknown): value is string {
        return looksLikeText(value);
    },
};
console.log(String(reader.isText('a')) + ' ' + String(reader.isText('')));
