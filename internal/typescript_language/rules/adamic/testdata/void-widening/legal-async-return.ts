const make: () => void = () => 'x';
async function hand(): Promise<() => void> { return make; }
void hand();
