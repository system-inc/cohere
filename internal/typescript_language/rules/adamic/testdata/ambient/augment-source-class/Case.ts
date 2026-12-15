import { Box } from "./library.js";
declare module "./library.js" { interface Box { extra: string } }
new Box().extra.length;
