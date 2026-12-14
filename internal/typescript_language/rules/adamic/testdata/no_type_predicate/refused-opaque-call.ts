function check(x: number | string): boolean { return true; }
function isNumber(x: number | string): x is number { return check(x); }
console.log(String(isNumber('a')));
