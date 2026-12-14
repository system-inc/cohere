// The interface's member claims nothing of its own, and the class implementing it proves its claim.
interface SchemaInterface<Value> {
    check(value: unknown): value is Value;
}
class TextSchema implements SchemaInterface<string> {
    check(value: unknown): value is string {
        return typeof value === 'string';
    }
}
const schema: SchemaInterface<string> = new TextSchema();
console.log(String(schema.check('a')) + ' ' + String(schema.check(1)));
