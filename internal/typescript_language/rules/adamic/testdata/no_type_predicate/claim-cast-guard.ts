// A boolean function cast to the predicate type is no producer this rule sees: adamic/no-unchecked-cast reports it.
type GuardType<Value> = (value: unknown) => value is Value;
const guard = ((value: unknown): boolean => value !== undefined) as GuardType<string>;
console.log(String(guard(1)));
