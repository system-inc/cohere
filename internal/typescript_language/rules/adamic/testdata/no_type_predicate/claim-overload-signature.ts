// An overload signature's predicate, which has no body of its own, beside an implementation that proves it.
function isText(value: unknown): value is string;
function isText(value: unknown): value is string {
    return typeof value === 'string';
}
console.log(String(isText('a')) + ' ' + String(isText(1)));
