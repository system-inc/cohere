function assertCondition(cond: boolean): asserts cond { if (cond) { throw new Error('bad'); } }
assertCondition(2 < 1);
console.log('asserted');
