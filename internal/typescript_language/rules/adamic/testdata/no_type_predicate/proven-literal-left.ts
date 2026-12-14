function isA(x: 'a' | 'b'): x is 'a' { return 'a' === x; }
console.log(String(isA('a')) + ' ' + String(isA('b')));
