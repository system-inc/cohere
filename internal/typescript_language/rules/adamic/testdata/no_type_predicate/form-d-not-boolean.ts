// Form (d) refuses a truthiness test of a field that isn't a boolean literal in every arm, here `0` and `1`.
type Pending = { readonly done: 0 };
type Done = { readonly done: 1; readonly value: string };
const rows: readonly (Pending | Done)[] = [{ done: 0 }, { done: 1, value: 'a' }];
const done = rows.filter((row) => !!row.done);
console.log(done.map((row) => row.value).join(' '));
