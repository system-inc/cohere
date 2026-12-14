// An arrow forwarding the unchanged parameter to this file's own proven predicate.
function isText(value: unknown): value is string {
    return typeof value === 'string';
}
const values: readonly unknown[] = ['a', 1, 'b'];
const texts = values.filter((value) => isText(value));
console.log(texts.join(' '));
