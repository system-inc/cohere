function fail(): never { throw new Error('failed'); }
function assert(expression: unknown): asserts expression { if (!expression) fail(); expression = false; }
assert('present');
console.log('asserted');
