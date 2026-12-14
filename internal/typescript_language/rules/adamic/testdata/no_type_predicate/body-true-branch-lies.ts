function guard(x: unknown): x is number { return typeof x === 'string'; }
console.log(String(guard('a')));
