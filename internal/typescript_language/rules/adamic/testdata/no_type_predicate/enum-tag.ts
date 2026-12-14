// A numeric enum tag can lie: any number is a member of an open enum, so 0 proves no layout.
enum Kind { Cat, Dog }
type Cat = { readonly kind: Kind.Cat; readonly name: string };
type Dog = { readonly kind: Kind.Dog; readonly bark: string };
function isCat(pet: Cat | Dog): pet is Cat { return pet.kind === 0; }
console.log(String(isCat({ kind: Kind.Cat, name: 'Tom' })));
