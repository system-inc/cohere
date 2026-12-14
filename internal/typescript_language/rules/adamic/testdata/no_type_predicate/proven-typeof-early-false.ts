function isNumber(x: number | string): x is number { if (typeof x !== 'number') { return false; } return true; }
console.log(String(isNumber(1)) + ' ' + String(isNumber('a')));
