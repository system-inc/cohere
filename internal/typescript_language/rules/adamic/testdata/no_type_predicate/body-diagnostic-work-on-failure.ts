function fail(message?: string): never { const error = new Error(message ?? 'failed'); throw error; }
function assert(expression: unknown, message?: string): asserts expression { if (!expression) { message = 'failed'; fail(message); } }
assert('present');
console.log('present');
