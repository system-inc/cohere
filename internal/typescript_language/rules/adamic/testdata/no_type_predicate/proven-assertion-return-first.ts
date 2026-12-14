function assertNumber(x: number | string): asserts x is number { if (typeof x === 'number') { return; } throw new Error('bad'); }
const value: number | string = 1;
assertNumber(value);
console.log(String(value + 1));
