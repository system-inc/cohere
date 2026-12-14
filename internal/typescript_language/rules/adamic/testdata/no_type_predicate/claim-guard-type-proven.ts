// A predicate in a type position claims nothing of its own, and the one producer passed through it proves its claim.
type GuardType<Value> = (value: unknown) => value is Value;
function isText(value: unknown): value is string {
    return typeof value === 'string';
}
function shout(value: unknown, guard: GuardType<string>): string {
    return guard(value) ? value.toUpperCase() : 'other';
}
console.log(shout('a', isText) + ' ' + shout(1, isText));
