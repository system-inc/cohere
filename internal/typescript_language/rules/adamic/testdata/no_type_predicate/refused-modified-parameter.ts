function isNumber(x: number | string): x is number { x = 1; return typeof x === 'number'; }
console.log(String(isNumber('a')));
