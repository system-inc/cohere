// Form (d): an inferred claim from a truthiness discriminant, a field that is one boolean literal in every arm.
type Placeholder = { readonly isPlaceholder: true };
type Loaded = { readonly isPlaceholder: false; readonly value: string };
const rows: readonly (Placeholder | Loaded)[] = [{ isPlaceholder: true }, { isPlaceholder: false, value: 'a' }];
const loaded = rows.filter((row) => !row.isPlaceholder);
console.log(loaded.map((row) => row.value).join(' '));
