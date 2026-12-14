function isNumber(x: number | string): x is number { if (typeof x === 'number') { return false; } return false; }
console.log(String(isNumber(1)));
