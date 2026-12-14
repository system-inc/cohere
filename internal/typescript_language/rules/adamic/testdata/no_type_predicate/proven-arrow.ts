const isText = (x: string | undefined): x is string => x !== undefined;
console.log(String(isText('a')) + ' ' + String(isText(undefined)));
