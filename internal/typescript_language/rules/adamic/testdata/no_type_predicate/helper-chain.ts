// Helpers chained against the file's order, so each pass of the fixed point proves one more.
function isText(value: unknown): value is string {
    return isTextAgain(value);
}
function isTextAgain(value: unknown): value is string {
    return isTextAtLast(value);
}
function isTextAtLast(value: unknown): value is string {
    return typeof value === 'string';
}
console.log(String(isText('a')) + ' ' + String(isText(1)));
