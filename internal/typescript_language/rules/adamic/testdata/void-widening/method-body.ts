const object = { make(): void {} };
object.make = () => 'x';
const wider: () => number | void = object.make;
const next = wider();
if (next) console.log(next.toFixed(1));
