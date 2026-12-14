function assertNumber(x: number | string): asserts x is number {}
assertNumber('a');
console.log('asserted');
