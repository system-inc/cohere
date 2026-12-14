function isString(text: unknown): text is string { return typeof text === 'string'; }
function guard(x: unknown): x is string { return isString(x); }
console.log(String(guard('a')) + ' ' + String(guard(1)));
