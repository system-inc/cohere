// A block body whose one return tsc infers `pet is Cat` from, through an optional chain the proof doesn't take as a
// test. It flows into no predicate-typed slot, and is judged all the same.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
function isCat(pet: Cat | Dog | undefined) {
    return pet?.kind === 'Cat';
}
console.log(String(isCat({ kind: 'Cat', name: 'Tom' })) + ' ' + String(isCat(undefined)));
