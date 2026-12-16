function make(): void;
function make(value: number): void;
function make(value?: number) { return value ?? 'x'; }
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
