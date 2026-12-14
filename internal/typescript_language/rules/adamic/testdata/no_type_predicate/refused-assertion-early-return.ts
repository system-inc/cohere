function assertNumber(x: number | string): asserts x is number { return; }
assertNumber('a');
console.log('asserted');
