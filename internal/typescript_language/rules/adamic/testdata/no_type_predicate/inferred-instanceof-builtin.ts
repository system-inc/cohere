// `instanceof` a built-in declared as an interface and a `var`, whose Symbol.hasInstance a program can redefine.
Object.defineProperty(Uint8Array, Symbol.hasInstance, { value: () => true });
const values: readonly unknown[] = ['not bytes'];
const bytes = values.filter((value) => value instanceof Uint8Array);
console.log(String(bytes[0]?.subarray(0).length));
