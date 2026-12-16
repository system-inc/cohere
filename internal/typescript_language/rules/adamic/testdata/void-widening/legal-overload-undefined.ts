declare function make(): void;
declare function make(): undefined;
const settle: (reason: unknown) => PromiseLike<undefined> | undefined = make;
void settle(0);
