import { make } from "./library.js";
declare module "./library.js" { interface Box { (): string } }
make()().length;
