// A `this` predicate on an interface's member, which keeps reporting in a type position.
type Leaf = { readonly leaf: true };
interface Tree {
    readonly leaf: boolean;
    isLeaf(): this is Leaf;
}
console.log('declared');
