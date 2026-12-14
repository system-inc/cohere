function fail(message?: string): never { throw new Error(message ?? 'failed'); }
function assert(expression: unknown, message?: string): asserts expression { if (!expression) { fail(message); } }
assert('present');
console.log('present');
