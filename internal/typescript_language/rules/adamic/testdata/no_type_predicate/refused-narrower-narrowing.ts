function isNumber(x: number | string): x is number { return x === 1; }
console.log(String(isNumber(2)));
