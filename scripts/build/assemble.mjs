import { cp, mkdir, rm, writeFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

process.chdir(fileURLToPath(new URL("../../", import.meta.url)));
const version = process.argv[2];
if (!version) throw new Error("Missing version");
const commit = execFileSync("git", ["rev-parse", "HEAD"], {
  encoding: "utf8",
}).trim();
const seed = "bin/.seed";
await rm(seed, { recursive: true, force: true });
await mkdir(seed + "/api", { recursive: true });
await cp("bin/knowledge-core", seed + "/api/knowledge-core");
// CI builds with hoisted dependencies because the updater rejects symlinks.
// CI 使用提升式依赖布局构建，因为升级程序拒绝符号链接。
const standalone = process.argv[3] === "--standalone";
await cp("web/.next/standalone", seed + "/web", {
  recursive: true,
  filter: (path) =>
    !/(^|[\\/])\.env.*$/.test(path) &&
    (standalone || !/(^|[\\/])node_modules$/.test(path)),
});
await cp("web/pnpm-lock.yaml", seed + "/web/pnpm-lock.yaml");
if (!standalone) {
  execFileSync(
    "pnpm",
    ["install", "--prod", "--frozen-lockfile", "--config.node-linker=hoisted"],
    { cwd: seed + "/web", stdio: "inherit", shell: process.platform === "win32" },
  );
}
const metadata = JSON.stringify({ version, commit }) + "\n";
await writeFile(seed + "/manifest.json", metadata);
await writeFile(seed + "/web/public/build-info.json", metadata);
execFileSync(
  "go",
  [
    "build",
    "-trimpath",
    "-ldflags=-s -w",
    "-o",
    seed + "/api/migrate",
    "./sql/migrate",
  ],
  {
    env: { ...process.env, GOOS: "linux", GOARCH: "amd64", CGO_ENABLED: "0" },
    stdio: "inherit",
  },
);
for (const dir of ["migrations", "sqlite"]) {
  await cp("sql/" + dir, seed + "/sql/" + dir, {
    recursive: true,
    filter: (path) => !path.endsWith(".go"),
  });
}
