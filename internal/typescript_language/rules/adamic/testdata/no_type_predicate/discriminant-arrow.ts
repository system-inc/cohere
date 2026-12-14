// A discriminant arrow returning its comparison.
type Cat = { readonly kind: 'Cat'; readonly name: string };
type Dog = { readonly kind: 'Dog'; readonly name: string };
type Pet = Cat | Dog;
const isDog = (pet: Pet): pet is Dog => pet.kind === 'Dog';
console.log(String(isDog({ kind: 'Dog', name: 'Rex' })) + ' ' + String(isDog({ kind: 'Cat', name: 'Tom' })));
