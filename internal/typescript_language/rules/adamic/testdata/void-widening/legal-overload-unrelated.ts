function make(value: string): void;
function make(value: number): number;
function make(value: string | number) { return typeof value === 'number' ? value : undefined; }
const wider: (value: number) => number | void = make;
const next = wider(1);
if (next) console.log(next.toFixed(1));
