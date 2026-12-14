// A declared value of the predicate type is no producer this rule sees: adamic/no-ambient-declarations reports it.
type GuardType<Value> = (value: unknown) => value is Value;
declare const guard: GuardType<string>;
console.log(String(guard('a')));
