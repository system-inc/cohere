function isText(x: string | undefined): x is string { return x !== undefined; }
console.log(String(isText('a')) + ' ' + String(isText(undefined)));
