const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");

const git = (...args) =>
  execFileSync("git", args, { encoding: "utf8" }).trimEnd();
const stable = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const rc = /^v\d+\.\d+\.\d+-rc\.[1-9]\d*$/;

function nextVersion(base, history) {
  const [major, minor, patch] = base.slice(1).split(".").map(BigInt);
  if (/^\w+(?:\([^)\n]+\))?!:|^BREAKING[ -]CHANGE:/m.test(history))
    return `v${major + 1n}.0.0`;
  if (/^feat(?:\([^)\n]+\))?:/m.test(history))
    return `v${major}.${minor + 1n}.0`;
  return `v${major}.${minor}.${patch + 1n}`;
}

// Recompute inside the publication queue so a concurrent release cannot invalidate the range.
// 在发布队列内重新计算，避免并发发行使变更范围失效。
async function plan({ github, context, core }) {
  assert.equal(context.ref, "refs/heads/main");
  assert.equal(git("rev-parse", "HEAD"), context.sha);
  git("merge-base", "--is-ancestor", "HEAD", "refs/remotes/origin/main");
  const releases = await github.paginate(github.rest.repos.listReleases, {
    ...context.repo,
    per_page: 100,
  });
  const published = releases
    .filter((r) => !r.draft)
    .sort((a, b) => b.published_at.localeCompare(a.published_at));
  const base = published.find(
    (r) => !r.prerelease && stable.test(r.tag_name),
  )?.tag_name;
  assert.ok(base, "Missing stable release");
  const daily = context.eventName === "schedule";
  const previous = daily
    ? published.find(
        (r) => r.tag_name === base || (r.prerelease && rc.test(r.tag_name)),
      ).tag_name
    : base;
  git("merge-base", "--is-ancestor", base, previous);
  git("merge-base", "--is-ancestor", previous, "HEAD");
  const range = previous + "..HEAD";
  let version = process.env.REQUESTED_VERSION;
  const tags = git("tag", "--list", "--sort=-version:refname").split("\n");
  if (daily) {
    const paths = git("diff", "--no-renames", "--name-only", "-z", range);
    if (
      !paths
        .split("\0")
        .some(
          (p) =>
            !p.endsWith(".md") &&
            /^(api|cmd|configs|deploy|internal|pkg|scripts|sql|third_party|tools|web)\/|^(Dockerfile|\.dockerignore|Justfile|go\.mod|go\.sum|docker-compose.*\.yaml)$/.test(
              p,
            ),
        )
    ) {
      core.info("No application changes since " + previous);
      return;
    }
    const target = nextVersion(
      base,
      git("log", "--format=%B", base + "..HEAD"),
    );
    const last = tags.find((t) => rc.test(t) && t.startsWith(target + "-rc."));
    version =
      target + "-rc." + (last ? BigInt(last.split(".").pop()) + 1n : 1n);
  } else {
    assert.equal(context.eventName, "workflow_dispatch");
    assert.ok(stable.test(version), "Expected vMAJOR.MINOR.PATCH");
    assert.notEqual(
      git("rev-parse", base + "^{commit}"),
      context.sha,
      "Already released",
    );
    const parts = version.slice(1).split(".").map(BigInt);
    const old = base.slice(1).split(".").map(BigInt);
    const index = parts.findIndex((n, i) => n !== old[i]);
    assert.ok(
      index >= 0 && parts[index] > old[index],
      "Version must exceed " + base,
    );
  }
  assert.ok(!tags.includes(version), "Tag already exists: " + version);
  const existing = releases.find((r) => r.tag_name === version);
  assert.ok(
    !existing || (existing.draft && existing.target_commitish === context.sha),
    "Conflicting release: " + version,
  );
  core.setOutput("version", version);
  core.setOutput("base", base);
  core.setOutput("previous", previous);
  return { version, base, previous };
}

module.exports = { plan, nextVersion };
