// Isolated HTTPS browser fixture: real Go binary, a temporary SQLite database and a production Next build.
// 隔离 HTTPS 浏览器环境：真实 Go 进程、临时 SQLite 与生产 Next 构建；绝不复用用户服务。
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createServer } from "node:https";
import {
  createServer as modelServer,
  Agent,
  request as httpRequest,
} from "node:http";
const directAgent = new Agent({ proxyEnv: {} });
const tlsPort = Number(process.env.KNOWLEDGE_CORE_WEB_TEST_PORT || 45469);
const nextPort = tlsPort - 1,
  apiPort = tlsPort - 2;
if (
  ![tlsPort, nextPort, apiPort].every(
    (port) => Number.isSafeInteger(port) && port > 1024 && port < 65536,
  )
)
  throw new Error("Invalid isolated test ports");
const directory = mkdtempSync(join(tmpdir(), "kc-real-web-"));
const env = Object.fromEntries(
  Object.entries(process.env).filter(
    ([key]) => !key.startsWith("KNOWLEDGE_CORE_"),
  ),
);
// Opt-in dedicated S3 browser fixture; never forward ambient production storage credentials.
// 仅显式接入独立 S3 浏览器测试桶，不继承环境中的生产存储凭据。
if (process.env.KNOWLEDGE_CORE_WEB_TEST_S3_ENDPOINT) {
  const bucket = process.env.KNOWLEDGE_CORE_WEB_TEST_S3_BUCKET;
  if (!bucket?.startsWith("kc-web-"))
    throw new Error("Dedicated kc-web- S3 test bucket required");
  for (const field of ["ENDPOINT", "ACCESS_KEY", "SECRET_KEY"]) {
    const value = process.env[`KNOWLEDGE_CORE_WEB_TEST_S3_${field}`];
    if (!value) throw new Error(`Missing dedicated S3 test ${field}`);
    env[`KNOWLEDGE_CORE_MEDIA_S3_${field}`] = value;
  }
  env.KNOWLEDGE_CORE_MEDIA_DRIVER = "s3";
  env.KNOWLEDGE_CORE_MEDIA_S3_BUCKET = bucket;
  env.KNOWLEDGE_CORE_MEDIA_S3_SECURE = "false";
}
const children = [];
let server;
let stopping = false;
function stop(code = 0) {
  if (stopping) return;
  stopping = true;
  server?.close();
  for (const child of children) child.kill("SIGTERM");
  setTimeout(() => {
    for (const child of children) child.kill("SIGKILL");
    rmSync(directory, { recursive: true, force: true });
    process.exit(code);
  }, 1500);
}
process.on("SIGTERM", () => stop());
process.on("SIGINT", () => stop());
process.on("uncaughtException", (error) => {
  console.error(error);
  stop(1);
});
process.on("unhandledRejection", (error) => {
  console.error(error);
  stop(1);
});
function launch(command, args, options) {
  const child = spawn(command, args, { stdio: "inherit", ...options });
  children.push(child);
  child.once("error", (error) => {
    console.error(error);
    stop(1);
  });
  child.once("exit", (code) => {
    if (!stopping) {
      console.error(`${command} stopped: ${code}`);
      stop(1);
    }
  });
  return child;
}
async function ready(url) {
  const until = Date.now() + 60000;
  while (!stopping && Date.now() < until) {
    try {
      if ((await fetch(url)).ok) return;
    } catch {
      // Startup may temporarily refuse connections; the loop has a fixed deadline.
      // 启动阶段允许短暂拒绝连接，轮询有固定截止时间。
    }
    await new Promise((done) => setTimeout(done, 150));
  }
  throw new Error(`Fixture did not become ready: ${url}`);
}
try {
  const binary = join(directory, "api"),
    config = join(directory, "config.yaml");
  writeFileSync(
    config,
    `server:\n  address: 127.0.0.1\n  port: ${apiPort}\ndatabase:\n  driver: sqlite\n  path: ${join(directory, "database.sqlite")}\nmedia:\n  driver: local\n  local-root: ${join(directory, "attachments")}\nidentity:\n  enabled: true\n  cookie-secure: true\n  web-base-url: https://localhost:${tlsPort}\nlogging:\n  level: error\n`,
  );
  execFileSync("go", ["build", "-o", binary, "./cmd"], {
    cwd: resolve(".."),
    env,
    stdio: "inherit",
  });
  if (process.env.KNOWLEDGE_CORE_WEB_TEST_AUTO_INIT !== "1")
    execFileSync(
      binary,
      [
        "init",
        "--config",
        config,
        "--email",
        "owner@example.com",
        "--name",
        "测试所有者",
        "--organization",
        "真实测试组织",
        "--password-stdin",
      ],
      {
        env,
        input: "Test-owner-password-2026!\n",
        stdio: ["pipe", "inherit", "inherit"],
      },
    );
  execFileSync(
    "openssl",
    [
      "req",
      "-x509",
      "-newkey",
      "rsa:2048",
      "-nodes",
      "-days",
      "1",
      "-keyout",
      join(directory, "key.pem"),
      "-out",
      join(directory, "cert.pem"),
      "-subj",
      "/CN=localhost",
      "-addext",
      "subjectAltName=DNS:localhost,IP:127.0.0.1",
    ],
    { stdio: "ignore" },
  );
  const model = modelServer(async (req, res) => {
    let body = "";
    req.setEncoding("utf8");
    for await (const chunk of req) body += chunk;
    const payload = JSON.parse(body);
    if (
      req.headers.authorization !== "Bearer fixture-key" ||
      req.url !== "/v1/chat/completions" ||
      (payload.stream && body.includes("禁止公开的内部草稿"))
    ) {
      res.writeHead(400).end();
      return;
    }
    if (payload.stream) {
      res.writeHead(200, { "Content-Type": "text/event-stream" });
      res.write(
        'data: {"choices":[{"delta":{"content":"公开文章的回答"}}]}\n\n',
      );
      res.end(
        'data: {"choices":[],"usage":{"total_tokens":18,"prompt_tokens":12,"completion_tokens":6}}\n\ndata: [DONE]\n\n',
      );
    } else {
      res.writeHead(200, { "Content-Type": "application/json" }).end(
        JSON.stringify({
          choices: [{ message: { content: "生成的文章摘要" } }],
          usage: { total_tokens: 8, prompt_tokens: 5, completion_tokens: 3 },
        }),
      );
    }
  });
  await new Promise((resolve) =>
    model.listen(apiPort - 1, "127.0.0.1", resolve),
  );
  launch(binary, ["--config", config], {
    env: {
      ...env,
      KNOWLEDGE_CORE_ACCESS_ENCRYPTION_KEY: Buffer.alloc(32, 2).toString("base64"),
      KNOWLEDGE_CORE_AI_ENCRYPTION_KEY: Buffer.alloc(32, 1).toString("base64"),
      KNOWLEDGE_CORE_AI_TRUSTED_BASE_URL:
        "http://127.0.0.1:" + (apiPort - 1) + "/v1",
    },
  });
  await ready(`http://127.0.0.1:${apiPort}/readyz`);
  launch(process.execPath, [".next/standalone/server.js"], {
    env: {
      ...env,
      NODE_ENV: "production",
      PORT: String(nextPort),
      HOSTNAME: "127.0.0.1",
      KNOWLEDGE_CORE_API_ORIGIN: `http://127.0.0.1:${apiPort}`,
    },
  });
  await ready(`http://127.0.0.1:${nextPort}/login`);
  server = createServer(
    {
      key: readFileSync(join(directory, "key.pem")),
      cert: readFileSync(join(directory, "cert.pem")),
    },
    (incoming, outgoing) => {
      const upstream = httpRequest(
        {
          hostname: "127.0.0.1",
          agent: directAgent,
          port: nextPort,
          path: incoming.url,
          method: incoming.method,
          headers: {
            ...incoming.headers,
            "x-forwarded-proto": "https",
            "x-forwarded-host": `localhost:${tlsPort}`,
          },
        },
        (response) => {
          outgoing.writeHead(response.statusCode || 502, response.headers);
          response.on("error", () => outgoing.destroy());
          response.pipe(outgoing);
        },
      );
      upstream.on("error", () => {
        if (outgoing.destroyed) return;
        if (outgoing.headersSent) {
          outgoing.destroy();
          return;
        }
        outgoing.writeHead(502);
        outgoing.end();
      });
      outgoing.on("close", () => upstream.destroy());
      incoming.on("aborted", () => upstream.destroy());
      incoming.pipe(upstream);
    },
  );
  server.listen(tlsPort, "127.0.0.1", () => {
    console.log("Isolated HTTPS fixture ready");
  });
} catch (error) {
  console.error(error);
  stop(1);
}
