const hidden: () => void = () => 'x';
function read(source: { make: () => number | void }): void {
    const next = source.make();
    if (next) console.log(next.toFixed(1));
}
read({ make(): void { return hidden(); } });
