import { make } from "./library.js";
declare module "./library.js" { interface Box { extra?: string; describe?(): string } }
make().extra?.length;
make().describe?.().length;
