function fail(message?: string): void { return; }
function assert(expression: unknown, message?: string): asserts expression { if (!expression) { fail(message); } }
assert('');
console.log('asserted');
