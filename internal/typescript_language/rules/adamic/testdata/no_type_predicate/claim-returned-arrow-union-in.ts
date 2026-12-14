// An arrow returned as the predicate type, whose inferred claim comes from an `in` that picks a member of a union.
type Cat = { readonly kind: 'Cat'; readonly meow: () => string };
type Dog = { readonly kind: 'Dog'; readonly bark: () => string };
type PetGuard = (pet: Cat | Dog) => pet is Cat;
function makeGuard(): PetGuard {
    return (pet) => 'meow' in pet;
}
const isCat = makeGuard();
function speak(pet: Cat | Dog): string {
    return isCat(pet) ? pet.meow() : pet.bark();
}
const rex = { kind: 'Dog' as const, bark: () => 'woof', meow: 'no' };
console.log(speak(rex));
