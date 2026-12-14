function isNumber(x: number | string): x is number { return typeof x === 'number'; }
console.log(String(isNumber(1)) + ' ' + String(isNumber('a')));
