const holder = { make: (): void => {} };
holder.make = () => 'x';
const { make } = holder;
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
