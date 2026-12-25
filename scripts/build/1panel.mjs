import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  rm,
  writeFile,
} from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";

const require = createRequire(
  new URL("../../web/package.json", import.meta.url),
);
const { parse, stringify } = require("yaml");
const version =
  process.env.RELEASE_VERSION ||
  (await readFile("pkg/version/VERSION", "utf8")).trim();
assert.match(version, /^v\d+\.\d+\.\d+(-rc\.[1-9]\d*)?$/);
const template = "deploy/1panel";
const app = parse(
  await readFile(template + "/data.yml", "utf8"),
).additionalProperties;
const fields = parse(await readFile(template + "/form.yml", "utf8"))
  .additionalProperties.formFields;
assert.equal(app.key, "knowledge-core");
assert.deepEqual(
  fields.map((f) => f.envKey),
  ["KC_SITE_URL", "PANEL_APP_PORT_HTTP"],
);

// Reuse production isolation, mounts and startup flags without exposing deployment secrets.
// 沿用生产环境的权限隔离、挂载和启动参数，排除部署密钥。
const compose = parse(await readFile("docker-compose.production.yaml", "utf8"));
const service = compose.services[app.key];
service.image = "ghcr.io/happyladysaucem/knowledge-core:" + version;
service.container_name = "${CONTAINER_NAME}";
service.networks = ["1panel-network"];
service.labels = { createdBy: "Apps" };
service.ports = ["127.0.0.1:${PANEL_APP_PORT_HTTP}:3000"];
service.environment = {
  GIN_MODE: "release",
  KNOWLEDGE_CORE_PANEL_IMAGE: version,
  KNOWLEDGE_CORE_WEB_ORIGIN: "${KC_SITE_URL}",
  KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL: "${KC_SITE_URL}",
};
assert.ok(service.command.includes("--managed"));
assert.ok(
  service.volumes.includes("app-releases:/var/lib/knowledge-core/updates"),
);
service.volumes = service.volumes.map((v) =>
  v.replace(/^app-releases:/, "./updates:"),
);
delete compose.volumes;
compose.networks = { "1panel-network": { external: true } };

const work = await mkdtemp(join(tmpdir(), "kc-panel-"));
try {
  const root = join(work, app.key);
  const detail = join(root, version.slice(1));
  await mkdir(detail + "/configs", { recursive: true });
  await mkdir(detail + "/scripts");
  for (const name of ["data.yml", "README.md", "sync.py"])
    await copyFile(template + "/" + name, root + "/" + name);
  await copyFile(template + "/form.yml", detail + "/data.yml");
  await copyFile(
    template + "/configs/config.yaml",
    detail + "/configs/config.yaml",
  );
  for (const name of ["init.sh", "upgrade.sh"]) {
    const script = template + "/scripts/" + name;
    execFileSync("bash", ["-n", script]);
    await copyFile(script, detail + "/scripts/" + name);
  }
  await writeFile(
    detail + "/docker-compose.yml",
    stringify(compose, { lineWidth: 0 }),
  );
  const icon = require("react-dom/server").renderToStaticMarkup(
    require("react").createElement(require("lucide-react").BookOpen, {
      x: 45,
      y: 45,
      size: 90,
      strokeWidth: 2.2,
      color: "white",
    }),
  );
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" width="180" height="180"><rect width="180" height="180" rx="45" fill="#2563eb"/>' +
    icon +
    "</svg>";
  const logo = await require("sharp")(Buffer.from(svg))
    .png({ palette: true })
    .toBuffer();
  assert.ok(logo.length < 10240);
  await writeFile(root + "/logo.png", logo);
  await copyFile(
    "web/node_modules/lucide-react/LICENSE",
    root + "/LICENSE-lucide",
  );
  await mkdir("dist", { recursive: true });
  const archive = "dist/knowledge-core-" + version + "-1panel.tar.gz";
  execFileSync("tar", [
    "--sort=name",
    "--owner=0",
    "--group=0",
    "--mtime=@0",
    "-czf",
    archive,
    "-C",
    work,
    app.key,
  ]);
  execFileSync("tar", ["-tzf", archive], { stdio: "inherit" });
} finally {
  await rm(work, { recursive: true, force: true });
}
