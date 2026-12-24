import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { createReadStream } from "node:fs";
import { mkdir, readFile, readdir, stat, writeFile } from "node:fs/promises";
import { strict as assert } from "node:assert";

const seed = "bin/.seed";
const { version, commit } = JSON.parse(await readFile(seed + "/manifest.json"));
const git = (...args) => execFileSync("git", args, { encoding: "utf8" }).trim();
assert.match(version, /^v\d+\.\d+\.\d+$/);
assert.equal(version, process.env.GITHUB_REF_NAME);
assert.equal(commit, git("rev-parse", "HEAD"));
git("merge-base", "--is-ancestor", commit, "refs/remotes/origin/release");
const previous = git("tag", "--merged", "HEAD^", "--sort=-version:refname")
  .split("\n")
  .find((tag) => /^v\d+\.\d+\.\d+$/.test(tag));
const notes = await readFile("docs/releases/" + version + ".md", "utf8").catch(
  (err) => {
    if (err.code !== "ENOENT") throw err;
    return git(
      "log",
      "--format=- %s",
      "-50",
      previous ? previous + "..HEAD" : "HEAD",
    ).slice(0, 6000);
  },
);
const archive = "knowledge-core-" + version + "-linux-amd64.tar.gz";
await mkdir("dist", { recursive: true });
const path = "dist/" + archive;
execFileSync("tar", [
  "--hard-dereference",
  "--exclude=*/node_modules/.bin",
  "-czf",
  path,
  "-C",
  seed,
  "api",
  "web",
  "sql",
  "manifest.json",
]);
const hash = createHash("sha256");
for await (const chunk of createReadStream(path)) hash.update(chunk);
const size = (await stat(path)).size;
assert.ok(size > 0 && size < 2 ** 31);
async function migrations(dir) {
  const files = (await readdir(seed + "/sql/" + dir, { recursive: true }))
    .filter((name) => name.endsWith(".sql"))
    .sort();
  assert.ok(files.length);
  return Promise.all(
    files.map(async (name) => ({
      name,
      sha256: createHash("sha256")
        .update(await readFile(seed + "/sql/" + dir + "/" + name))
        .digest("hex"),
    })),
  );
}
const manifest = {
  source_branch: "release",
  version,
  commit,
  notes,
  published_at: new Date().toISOString(),
  platform: "linux/amd64",
  runtime: "node24-musl",
  min_launcher: 1,
  min_version: "v0.1.0-rc.1",
  rollback_compatible: false,
  archive,
  size,
  sha256: hash.digest("hex"),
  migrations: {
    sqlite: await migrations("sqlite"),
    postgres: await migrations("migrations"),
  },
};
const raw = JSON.stringify(manifest, null, 2) + "\n";
assert.ok(Buffer.byteLength(raw) <= 65536);
await writeFile("dist/manifest.json", raw);
