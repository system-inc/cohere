function make(): void;
function make(value: number): void;
function make(value?: number) { void value; }
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
