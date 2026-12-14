// An `in` that picks a member of a union, in a block body: a Dog carrying a `meow` of its own passes as a Cat.
type Cat = { readonly kind: 'Cat'; readonly meow: () => string };
type Dog = { readonly kind: 'Dog'; readonly bark: () => string };
function isCat(pet: Cat | Dog) {
    return 'meow' in pet;
}
function speak(pet: Cat | Dog): string {
    return isCat(pet) ? pet.meow() : pet.bark();
}
const rex = { kind: 'Dog' as const, bark: () => 'woof', meow: 'no' };
console.log(speak(rex));
