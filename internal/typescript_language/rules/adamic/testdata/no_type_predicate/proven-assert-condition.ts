function assertCondition(cond: boolean): asserts cond { if (!cond) { throw new Error('bad'); } }
assertCondition(1 < 2);
console.log('asserted');
