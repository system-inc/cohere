// An arrow forwarding the unchanged parameter to this file's own function, whose inferred claim is proven.
function isWord(value: unknown) {
    return typeof value === 'string';
}
const values: readonly unknown[] = ['a', 1, 'b'];
const words = values.filter((value) => isWord(value));
console.log(words.join(' '));
