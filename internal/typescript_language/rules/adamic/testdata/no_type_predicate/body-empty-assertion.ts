function guard(x: unknown): asserts x is number {}
guard('a');
console.log('asserted');
