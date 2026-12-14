function isString(text: unknown): text is string { return typeof text === 'string'; }
console.log(String(isString('a')) + ' ' + String(isString(1)));
