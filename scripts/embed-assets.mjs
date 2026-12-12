import { cp, mkdir, rm } from "node:fs/promises";

await rm("web/dist", { recursive: true, force: true });
await mkdir("web", { recursive: true });
await cp("dist", "web/dist", { recursive: true });
