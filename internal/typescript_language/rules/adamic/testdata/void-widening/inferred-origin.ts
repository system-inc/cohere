const hidden: () => void = () => 'x';
const make = hidden;
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
