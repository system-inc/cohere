function isNumber(x: number | string): x is number { return true; }
console.log(String(isNumber('a')));
