// An arrow negating this file's own proven predicate, proven through the predicate's false side.
function isMissing(value: string | undefined): value is undefined {
    return value === undefined;
}
const values: readonly (string | undefined)[] = ['a', undefined, 'b'];
const present = values.filter((value) => !isMissing(value));
console.log(present.join(' '));
