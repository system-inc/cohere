import { make } from "./library.js";
declare module "./library.js" { interface Box { extra: string } }
make().extra.length;
