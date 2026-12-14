// An arrow passed to filter, whose claim tsc infers from a test the proof takes.
const values: readonly (number | undefined)[] = [1, undefined, 2];
const present = values.filter((value) => value !== undefined);
console.log(present.map((value) => String(value)).join(' '));
