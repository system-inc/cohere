import { make } from "./library.js";
declare module "./library.js" { interface Box { extra?: string; label: string } }
make().label.length;
