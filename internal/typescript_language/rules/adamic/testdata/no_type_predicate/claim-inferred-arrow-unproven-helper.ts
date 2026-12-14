// An arrow with no written return type, assigned to the predicate type: tsc infers `value is string` from the
// helper's claim, which the helper's body doesn't prove, so neither does the arrow's.
type GuardType<Value> = (value: unknown) => value is Value;
function looksLikeText(value: unknown): value is string {
    return typeof value === 'string' && value.length > 0;
}
const isText: GuardType<string> = (value) => looksLikeText(value);
console.log(String(isText('a')) + ' ' + String(isText('')));
