function isAB(x: 'a' | 'b' | 'c'): x is 'a' | 'b' { return x === 'a' || x === 'b'; }
console.log(String(isAB('b')) + ' ' + String(isAB('c')));
