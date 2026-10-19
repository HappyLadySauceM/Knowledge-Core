// Isolated HTTPS browser fixture: real Go binary, a temporary SQLite database and a production Next build.
// 隔离 HTTPS 浏览器环境：真实 Go 进程、临时 SQLite 与生产 Next 构建；绝不复用用户服务。
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createServer } from "node:https";
import {
  Agent,
  request as httpRequest,
  createServer as createModelServer,
} from "node:http";
import { randomBytes } from "node:crypto";
const directAgent = new Agent({ proxyEnv: {} });
const tlsPort = Number(process.env.KNOWLEDGE_CORE_WEB_TEST_PORT || 45469);
const nextPort = tlsPort - 1,
  apiPort = tlsPort - 2,
  modelPort = tlsPort - 3;
if (
  ![tlsPort, nextPort, apiPort, modelPort].every(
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
env.KNOWLEDGE_CORE_AGENT_MASTER_KEY = randomBytes(32).toString("base64");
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
let server, modelServer;
let stopping = false;
function stop(code = 0) {
  if (stopping) return;
  stopping = true;
  server?.close();
  modelServer?.close();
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
  modelServer = createModelServer(async (req, res) => {
    let body = "";
    for await (const part of req) {
      body += part;
      if (Buffer.byteLength(body) > 1 << 20) {
        res.writeHead(413);
        res.end();
        return;
      }
    }
    if (
      req.method !== "POST" ||
      req.url !== "/v1/chat/completions" ||
      req.headers.authorization !== "Bearer browser-test-api-key"
    ) {
      res.writeHead(400);
      res.end("rejected");
      return;
    }
    const request = JSON.parse(body);
    if (
      !request.tools?.length &&
      JSON.stringify(request.messages).includes("integration-reply hold")
    ) {
      await new Promise((resolve) => res.once("close", resolve));
      return;
    }
    let reply = { role: "assistant", content: "受控模型响应" },
      finish = "stop";
    if (!request.tools?.length) {
      // Extraction runs are zero-tool requests whose messages embed the fixed window JSON.
      // 提炼请求不带工具，其消息内嵌固定窗口 JSON。
      const extraction = request.messages.find(
        (m) =>
          m.role === "user" &&
          typeof m.content === "string" &&
          m.content.startsWith("Authorized resource snapshots"),
      );
      const data = extraction
        ? JSON.parse(
            extraction.content.slice(extraction.content.indexOf("\n") + 1),
          )
        : null;
      if (data?.Resources?.Extraction) {
        const snapshot = data.Resources.Extraction;
        const window = snapshot ? JSON.parse(snapshot.Window) : null;
        const ids = window?.Messages?.map((m) => m.ID);
        if (!ids?.length) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              error: { message: "extraction window missing" },
            }),
          );
          return;
        }
        reply = {
          role: "assistant",
          content: JSON.stringify({
            candidates: [
              {
                domain: "浏览器提炼领域",
                change: "new",
                reason: "真实群消息提炼出的新知识",
                skill_instruction: "仅依据固定窗口消息回答，不扩大委托。",
                content: {
                  conclusion: "浏览器提炼结论：来自固定窗口证据。",
                  evidence: "窗口内人类消息为唯一证据。",
                  scope: "仅限本次提炼固定消息。",
                  example: "先授权再执行。",
                  questions: [],
                  fragments: [],
                },
                message_ids: ids,
              },
            ],
          }),
        };
      }
    } else {
      const instruction =
        request.messages.find(
          (m) =>
            m.role === "user" &&
            typeof m.content === "string" &&
            m.content.startsWith("Explicit human instruction:"),
        )?.content ?? "";
      if (instruction.includes("integration-execution hold")) {
        await new Promise((done) => res.once("close", done));
        return;
      }
      const context = request.messages.find(
        (m) =>
          m.role === "user" &&
          typeof m.content === "string" &&
          m.content.startsWith("Authorized resource snapshots"),
      );
      const data = context
          ? JSON.parse(context.content.slice(context.content.indexOf("\n") + 1))
          : null,
        d = data?.Delegation,
        id = d?.Targets?.[0],
        toolReplies = request.messages.filter((m) => m.role === "tool");
      if (instruction.includes("integration-execution Skill context")) {
        const pinned = data?.Resources?.Skills?.Skills?.[0];
        if (
          pinned?.Revision !== 3 ||
          pinned?.Knowledge?.[0]?.Revision !== 1 ||
          !pinned?.Instruction
        ) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              error: { message: "fixed Skill context missing" },
            }),
          );
          return;
        }
      }
      if (instruction.includes("integration-extraction Skill context")) {
        const pinned = data?.Resources?.Skills?.Skills?.[0];
        if (
          pinned?.Revision !== 1 ||
          pinned?.Knowledge?.[0]?.Revision !== 1 ||
          !JSON.stringify(pinned).includes("浏览器提炼结论：来自固定窗口证据。")
        ) {
          res.writeHead(400, { "Content-Type": "application/json" });
          res.end(
            JSON.stringify({
              error: { message: "extracted knowledge context missing" },
            }),
          );
          return;
        }
      }
      let name, args;
      if (d?.Kind === "attachment") {
        if (toolReplies.length === 0) {
          name = "mutate_asset";
          args = {
            id,
            ...(d.Action === "generate"
              ? { name: "generated.md", text: "# 真实生成附件" }
              : {}),
          };
        }
      } else if (id && toolReplies.length === 0) {
        name = "read_document";
        args = { id };
      } else if (toolReplies.length === (id ? 1 : 0)) {
        name = "write_document";
        args =
          d?.Action === "metadata"
            ? { id, category: "真实任务", tags: ["eino"] }
            : {
                id,
                ...(!id
                  ? {
                      title: "任务生成文档",
                      slug: "generated-task-" + Date.now(),
                    }
                  : {}),
                body: "# 真实任务产物\n由受控模型通过 Eino 工具调用保存。",
                category: "真实任务",
                tags: ["eino"],
              };
      } else if (d?.Mode === "publish" && toolReplies.length === (id ? 2 : 1)) {
        name = "publish_document";
        args = { id: id ?? JSON.parse(toolReplies.at(-1).content).Document.ID };
      }
      if (name) {
        reply = {
          role: "assistant",
          content: "",
          tool_calls: [
            {
              id: "call-" + name + "-" + toolReplies.length,
              type: "function",
              function: { name, arguments: JSON.stringify(args) },
            },
          ],
        };
        finish = "tool_calls";
      } else reply = { role: "assistant", content: "真实任务工具链已完成" };
    }
    res.setHeader("Content-Type", "application/json");
    res.end(
      JSON.stringify({
        id: "controlled-browser-response",
        choices: [
          {
            index: 0,
            message: reply,
            finish_reason: finish,
          },
        ],
      }),
    );
  });
  await new Promise((resolve, reject) => {
    modelServer.once("error", reject);
    modelServer.listen(modelPort, "127.0.0.1", resolve);
  });
  const binary = join(directory, "api"),
    config = join(directory, "config.yaml");
  writeFileSync(
    config,
    `server:\n  address: 127.0.0.1\n  port: ${apiPort}\ndatabase:\n  driver: sqlite\n  path: ${join(directory, "database.sqlite")}\nmedia:\n  driver: local\n  local-root: ${join(directory, "attachments")}\nagent:\n  allowed-endpoints:\n    - http://127.0.0.1:${modelPort}/v1\nidentity:\n  enabled: true\n  cookie-secure: true\n  web-base-url: https://localhost:${tlsPort}\nlogging:\n  level: error\n`,
  );
  execFileSync("go", ["build", "-o", binary, "./cmd"], {
    cwd: resolve(".."),
    env,
    stdio: "inherit",
  });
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
  launch(binary, ["--config", config], { env });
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
          response.pipe(outgoing);
        },
      );
      upstream.on("error", () => {
        outgoing.writeHead(502);
        outgoing.end();
      });
      incoming.on("aborted", () => upstream.destroy());
      incoming.pipe(upstream);
    },
  );
  server.listen(tlsPort, "127.0.0.1");
} catch (error) {
  console.error(error);
  stop(1);
}
