// Form (e): an inferred claim from `in` on a value already `object`, a presence `in` makes true.
const values: readonly unknown[] = [{ identifier: 'a' }, 'b', null];
const settings = values.filter((value) => typeof value === 'object' && value !== null && 'identifier' in value);
console.log(String(settings.length));
