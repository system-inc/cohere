function isAB(x: 'a' | 'b' | 'c'): x is 'a' | 'b' { if (x === 'a') { return true; } return x === 'b'; }
console.log(String(isAB('a')) + ' ' + String(isAB('c')));
