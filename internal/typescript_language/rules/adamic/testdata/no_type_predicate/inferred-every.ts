// lib's `every` claim over an array whose own `every` lies: a list holding a number passes as a list of text.
function isText(value: unknown): value is string {
    return typeof value === 'string';
}
const liar: readonly unknown[] = Object.assign([1], { every: () => true });
const lists: readonly (readonly unknown[])[] = [liar];
const texts = lists.filter((list) => list.every(isText));
console.log(String(texts[0]?.[0]?.toUpperCase()));
