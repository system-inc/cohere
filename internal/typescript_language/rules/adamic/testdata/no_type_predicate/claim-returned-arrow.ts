// An arrow returned as the predicate type: tsc infers `pet is Cat` from an optional chain, a read the proof
// doesn't take as a test.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
type PetGuard = (pet: Cat | Dog | undefined) => pet is Cat;
function makeGuard(): PetGuard {
    return (pet) => pet?.kind === 'Cat';
}
const isCat = makeGuard();
console.log(String(isCat({ kind: 'Cat', name: 'Tom' })) + ' ' + String(isCat(undefined)));
