// instanceof a class whose static side answers with the global Function's Symbol.hasInstance, the prototype walk.
class Cat {
    readonly name: string = 'Tom';
}
function isCat(value: Cat | string): value is Cat {
    return value instanceof Cat;
}
console.log(String(isCat(new Cat())) + ' ' + String(isCat('Tom')));
