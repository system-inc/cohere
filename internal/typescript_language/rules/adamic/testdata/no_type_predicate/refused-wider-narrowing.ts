function isOne(x: number | string): x is 1 { return typeof x === 'number'; }
console.log(String(isOne(2)));
