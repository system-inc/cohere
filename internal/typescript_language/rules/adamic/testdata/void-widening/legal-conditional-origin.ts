function onFrame() { }
const onIdle = (): void => undefined;
const idle = Number('1');
const make = idle > 0 ? onIdle : onFrame;
const wider: () => number | void = make;
wider();
