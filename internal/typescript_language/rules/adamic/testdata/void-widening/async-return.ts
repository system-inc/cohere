const make: () => void = () => 'x';
async function hand(): Promise<() => number | void> { return make; }
void hand().then((wider) => {
    const next = wider();
    if (next) console.log(next.toFixed(1));
});
