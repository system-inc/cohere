// W2: a tagged template runs a function between the test and the return, with no call node in it.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
type Pet = Cat | Dog;
function note(parts: TemplateStringsArray, pet: Pet): string { return parts.join(pet.name); }
function isCat(pet: Pet): pet is Cat {
    if (pet.kind === 'Cat') {
        note`${pet}`;
        return true;
    }
    return false;
}
console.log(String(isCat({ kind: 'Cat', name: 'Tom' })));
