import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { createReadStream } from "node:fs";
import { mkdir, readFile, readdir, stat, writeFile } from "node:fs/promises";
import { strict as assert } from "node:assert";

const seed = "bin/.seed";
const { version, commit } = JSON.parse(await readFile(seed + "/manifest.json"));
const git = (...args) => execFileSync("git", args, { encoding: "utf8" }).trim();
assert.match(version, /^v\d+\.\d+\.\d+(-rc\.[1-9]\d*)?$/);
assert.equal(version, process.env.RELEASE_VERSION);
assert.equal(commit, git("rev-parse", "HEAD"));
git("merge-base", "--is-ancestor", commit, "refs/remotes/origin/main");
const {
  BASE_STABLE: base,
  PREVIOUS_RELEASE: previous,
  GITHUB_REPOSITORY: repo,
} = process.env;
const url = "https://github.com/" + repo;
const range = previous + "..HEAD";
const compare = `[完整变更 · ${previous} → ${version}](${url}/compare/${previous}...${version})`;

function changes(grouped) {
  const groups = new Map();
  for (const line of git("log", "-50", "--format=%h %s", range).split("\n")) {
    const [sha, ...words] = line.split(" ");
    const subject = words
      .join(" ")
      .replace(/\(#(\d+)\)$/, "([#$1](" + url + "/pull/$1))");
    const title = !grouped
      ? ""
      : /^\w+(?:\([^)]+\))?!:/.test(subject)
        ? "⚠️ 不兼容变更"
        : /^feat[(:]/.test(subject)
          ? "✨ 新增功能"
          : /^fix[(:]/.test(subject)
            ? "🐛 问题修复"
            : "🛠️ 其他改进";
    if (!groups.has(title)) groups.set(title, []);
    groups.get(title).push(`- [\`${sha}\`](${url}/commit/${sha}) ${subject}`);
  }
  return [...groups]
    .map(
      ([title, lines]) =>
        (title ? "### " + title + "\n\n" : "") + lines.join("\n"),
    )
    .join("\n\n")
    .slice(0, 6000);
}

async function releaseNotes() {
  if (version.includes("-rc.")) {
    return `> **候选版，仅供测试。** 请使用独立环境和数据副本。正式版用户不会收到此次更新。

- **版本** \`${version}\`
- **来源** main @ [\`${commit}\`](${url}/commit/${commit})
- **基准正式版** [${base}](${url}/releases/tag/${base})
- **上次发布** [${previous}](${url}/releases/tag/${previous})

### 自 ${previous} 以来的变更

${changes(false)}`;
  }
  try {
    return (await readFile("docs/releases/" + version + ".md", "utf8")).trim();
  } catch (err) {
    if (err.code !== "ENOENT") throw err;
    const authors = git("log", "--format=%aN", range).split("\n");
    return `## 更新亮点\n\n${changes(true)}\n\n贡献者 · ${[...new Set(authors)].join("、")}`;
  }
}
const notes = (await releaseNotes()) + "\n\n" + compare;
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
  source_branch: "main",
  version,
  commit,
  notes,
  published_at: new Date().toISOString(),
  platform: "linux/amd64",
  runtime: "node24-musl",
  min_launcher: 2,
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
