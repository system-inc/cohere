// An assertion whose normal return narrows to less than it claims: stage 0 asks for exactly the target.
function assertNumber(x: number | string): asserts x is number { if (x !== 1) { throw new Error('other'); } }
const value: number | string = 1;
assertNumber(value);
console.log(String(value));
