function guard(x: unknown = 42): x is number { return typeof x === 'number'; }
console.log(String(guard()));
