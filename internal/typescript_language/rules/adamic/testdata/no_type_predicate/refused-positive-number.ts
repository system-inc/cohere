function isNumber(x: number | string): x is number { return typeof x === 'number' && x > 0; }
console.log(String(isNumber(-1)));
