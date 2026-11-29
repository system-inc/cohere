// Written for TestTokenRangeStartsWhereTheScannerDoes: the shapes no other fixture of the module writes, each
// once, so the corpus reaches every kind of node the whole module did.

class Base {
    describe() {
        return 'base';
    }
}

class Derived extends Base {
    describe() {
        return super.describe() + ' derived';
    }
}

function combine(flags, mask, count) {
    let result = flags & mask;
    result &= 0xff;
    result |= 0x01;
    result *= count;
    result >>= 1;
    const shifted = result >> 2;
    if (shifted >= 1 && 'length' in [shifted]) {
        debugger;
    }
    for (let index = 0; index < count; index++);
    return new Derived().describe() + shifted;
}

export { combine };
