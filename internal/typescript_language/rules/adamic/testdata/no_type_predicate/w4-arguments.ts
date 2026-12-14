// W4: arguments can alias a parameter in sloppy code, so a body naming it is not proven.
function isText(value: unknown): value is string {
    const count = arguments.length;
    return typeof value === 'string';
}
console.log(String(isText('a')) + ' ' + String(isText(1)));
