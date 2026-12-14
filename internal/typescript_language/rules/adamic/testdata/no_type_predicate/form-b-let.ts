// Form (b) refuses a discriminant against a `let`, even one whose type is one literal.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
let catKind: 'Cat' = 'Cat';
const pets: readonly (Cat | Dog)[] = [{ kind: 'Cat', name: 'Tom' }, { kind: 'Dog', name: 'Rex' }];
const cats = pets.filter((pet) => pet.kind === catKind);
console.log(cats.map((cat) => cat.name).join(' '));
