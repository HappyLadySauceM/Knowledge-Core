const { createReadStream, statSync, readFileSync } = require("node:fs");
const { createHash } = require("node:crypto");
const assert = require("node:assert/strict");

// Keep the release in draft until every asset has been uploaded intact.
// 在全部附件完整上传之前保持发行版为草稿。
module.exports = async ({ github, context }) => {
  const { version, commit, archive, notes, sha256 } = JSON.parse(
    readFileSync("dist/manifest.json"),
  );
  assert.equal(context.ref, "refs/heads/main");
  assert.equal(version, process.env.RELEASE_VERSION);
  const prerelease = version.includes("-rc.");
  assert.equal(prerelease, context.eventName === "schedule");
  assert.equal(context.sha, commit);
  assert.equal(archive, "knowledge-core-" + version + "-linux-amd64.tar.gz");
  const repo = context.repo;
  const panel = "knowledge-core-" + version + "-1panel.tar.gz";
  const files = [
    panel,
    archive,
    "manifest.json",
    "manifest.sig",
    "release.pub",
  ];
  const base = `https://github.com/${repo.owner}/${repo.repo}/releases/download/${version}`;
  const labels = [
    "1Panel 本地安装",
    "Linux amd64 启动器升级包",
    "升级清单",
    "清单签名",
    "验签公钥",
  ];
  const rows = files.map((name, i) => {
    const size = statSync("dist/" + name).size;
    const label =
      size < 1024
        ? size + " B"
        : size < 1048576
          ? (size / 1024).toFixed(1) + " KiB"
          : (size / 1048576).toFixed(1) + " MiB";
    return `| ${labels[i]} | [${name}](${base}/${name}) | ${label} |`;
  });
  const body = [
    "## Download / 下载",
    "",
    "| 用途 | 文件 | 大小 |",
    "|---|---|---:|",
    ...rows,
    "",
    `**容器镜像** \`${process.env.GHCR}:${version}\``,
    "",
    notes,
  ].join("\n");
  const params = {
    ...repo,
    tag_name: version,
    target_commitish: commit,
    name: prerelease ? version + " (RC)" : version,
    body,
    draft: true,
    prerelease,
  };
  const releases = await github.paginate(github.rest.repos.listReleases, {
    ...repo,
    per_page: 100,
  });
  const existing = releases.find((r) => r.tag_name === version);
  assert.ok(
    !existing || (existing.draft && existing.target_commitish === commit),
  );
  const { data: draft } = existing
    ? await github.rest.repos.updateRelease({
        ...params,
        release_id: existing.id,
      })
    : await github.rest.repos.createRelease(params);
  const url = new URL(draft.upload_url.split("{")[0]);
  assert.equal(url.origin, "https://uploads.github.com");
  for (const name of files) {
    const file = "dist/" + name;
    url.searchParams.set("name", name);
    const size = statSync(file).size;
    const digest =
      name === archive
        ? sha256
        : createHash("sha256").update(readFileSync(file)).digest("hex");
    const old = draft.assets.find((asset) => asset.name === name);
    if (old) {
      if (old.size === size && old.digest === "sha256:" + digest) continue;
      await github.rest.repos.deleteReleaseAsset({ ...repo, asset_id: old.id });
    }
    const response = await fetch(url, {
      method: "POST",
      redirect: "error",
      duplex: "half",
      headers: {
        Authorization: "Bearer " + process.env.GITHUB_TOKEN,
        "Content-Type": "application/octet-stream",
        "Content-Length": String(size),
      },
      body: createReadStream(file),
      signal: AbortSignal.timeout(15 * 60 * 1000),
    });
    if (!response.ok)
      throw new Error(
        "Upload failed for " + name + " (" + response.status + ")",
      );
    const asset = await response.json();
    assert.equal(asset.size, size);
    assert.equal(asset.digest, "sha256:" + digest);
  }
  await github.rest.repos.updateRelease({
    ...repo,
    release_id: draft.id,
    draft: false,
    target_commitish: commit,
    prerelease,
    make_latest: prerelease ? "false" : "true",
  });
};
