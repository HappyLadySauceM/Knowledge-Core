const { createReadStream, statSync, readFileSync } = require("node:fs");
const { createHash } = require("node:crypto");
const assert = require("node:assert/strict");

// Keep the release in draft until every asset has been uploaded intact.
// 在全部附件完整上传之前保持发行版为草稿。
module.exports = async ({ github, context }) => {
  const { version, commit, archive, notes, sha256 } = JSON.parse(
    readFileSync("dist/manifest.json"),
  );
  assert.equal(context.ref, "refs/tags/" + version);
  assert.equal(context.sha, commit);
  assert.equal(archive, "knowledge-core-" + version + "-linux-amd64.tar.gz");
  const repo = context.repo;
  const { data: draft } = await github.rest.repos.createRelease({
    ...repo,
    tag_name: version,
    target_commitish: "main",
    name: version,
    body: notes,
    draft: true,
  });
  const url = new URL(draft.upload_url.split("{")[0]);
  assert.equal(url.origin, "https://uploads.github.com");
  for (const name of [
    archive,
    "knowledge-core-" + version + "-1panel.tar.gz",
    "manifest.json",
    "manifest.sig",
    "release.pub",
  ]) {
    const file = "dist/" + name;
    url.searchParams.set("name", name);
    const size = statSync(file).size;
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
    const digest =
      name === archive
        ? sha256
        : createHash("sha256").update(readFileSync(file)).digest("hex");
    assert.equal(asset.digest, "sha256:" + digest);
  }
  await github.rest.repos.updateRelease({
    ...repo,
    release_id: draft.id,
    draft: false,
    make_latest: process.env.PROMOTE_STABLE,
  });
};
