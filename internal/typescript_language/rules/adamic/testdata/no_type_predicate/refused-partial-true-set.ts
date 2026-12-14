function isNumber(x: number | string): x is number { if (x === 1) { return true; } throw new Error('rest'); }
console.log(String(isNumber(1)));
