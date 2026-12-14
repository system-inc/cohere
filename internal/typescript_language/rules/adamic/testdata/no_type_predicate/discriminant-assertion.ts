// A discriminant assertion that throws on every other member.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
type Pet = Cat | Dog;
function assertCat(pet: Pet): asserts pet is Cat { if (pet.kind !== 'Cat') { throw new Error('dog'); } }
const pet: Pet = { kind: 'Cat', name: 'Tom' };
assertCat(pet);
console.log(pet.name);
