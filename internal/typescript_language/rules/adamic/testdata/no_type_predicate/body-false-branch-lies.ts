function guard(x: unknown): x is number { return typeof x === 'number' && x > 0; }
console.log(String(guard(-1)));
