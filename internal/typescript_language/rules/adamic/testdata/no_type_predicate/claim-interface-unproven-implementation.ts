// The interface's member claims nothing of its own. The class implementing it claims `value is string`, and its
// body hands the test to a boolean function, which proves nothing.
interface SchemaInterface<Value> {
    check(value: unknown): value is Value;
}
function looksLikeText(value: unknown): boolean {
    return typeof value === 'string' && value.length > 0;
}
class TextSchema implements SchemaInterface<string> {
    check(value: unknown): value is string {
        return looksLikeText(value);
    }
}
const schema: SchemaInterface<string> = new TextSchema();
console.log(String(schema.check('a')) + ' ' + String(schema.check('')));
