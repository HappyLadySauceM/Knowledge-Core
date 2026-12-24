import { cp, mkdir, rm, writeFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

process.chdir(fileURLToPath(new URL("../../", import.meta.url)));
const version = process.argv[2];
if (!version) throw new Error("Missing version");
const commit = execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim();
const seed = "bin/.seed";
await rm(seed, { recursive: true, force: true });
await mkdir(seed + "/api", { recursive: true });
await cp("bin/knowledge-core", seed + "/api/knowledge-core");
await cp("web/.next/standalone", seed + "/web", {
  recursive: true,
  filter: (path) => !/(^|[\\/])(node_modules|\.env.*)$/.test(path),
});
await cp("web/pnpm-lock.yaml", seed + "/web/pnpm-lock.yaml");
execFileSync("pnpm", [
  "install", "--prod", "--frozen-lockfile", "--config.node-linker=hoisted",
], { cwd: seed + "/web", stdio: "inherit", shell: process.platform === "win32" });
await writeFile(seed + "/manifest.json", JSON.stringify({version, commit}) + "\n");
