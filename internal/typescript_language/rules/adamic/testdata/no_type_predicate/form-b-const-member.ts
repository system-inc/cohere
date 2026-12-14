// Form (b): an inferred claim from a discriminant against an `as const` member, over a closed union.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
const PetKind = { Cat: 'Cat', Dog: 'Dog' } as const;
const pets: readonly (Cat | Dog)[] = [{ kind: 'Cat', name: 'Tom' }, { kind: 'Dog', name: 'Rex' }];
const cats = pets.filter((pet) => pet.kind === PetKind.Cat);
console.log(cats.map((cat) => cat.name).join(' '));
