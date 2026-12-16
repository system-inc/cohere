const make: () => void = () => {};
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
