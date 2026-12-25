"use client";
import { SettingSwitch } from "./ui/setting-switch";
import { useState, useRef, useEffect } from "react";
import { Sparkles, Copy, PlugZap, KeyRound, ShieldCheck } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import { useData, useAction, ask } from "./desk-data";

type Mark = { mark: (dirty: boolean) => void };
type Config = {
  Version: number;
  URL: string;
  SummaryModel: string;
  ChatModel: string;
  Prompt: string;
  Minute: number;
  Daily: number;
  Total: number;
  Output: number;
  Chat: boolean;
  Summary: boolean;
  Ready: boolean;
  HasKey: boolean;
};
export function AgentSettings({ page, mark }: Mark & { page: "ai" | "mcp" }) {
  const data = useData<Config>("/admin/ai/settings", page === "ai");
  if (page === "mcp") return <Access mark={mark} />;
  return data.data ? (
    <Models config={data.data} mark={mark} />
  ) : (
    <p className="notice">{data.error ? message(data.error) : "正在加载…"}</p>
  );
}
function Models({ config, mark }: Mark & { config: Config }) {
  const [draft, set] = useState<Config>(),
    [key, secret] = useState(""),
    [clear, remove] = useState(false),
    [result, status] = useState(""),
    [testing, test] = useState(false);
  const { busy, run, notice } = useAction();
  const client = useQueryClient();
  const v = draft ?? config;
  const update = (change: Partial<Config>) => {
    set({ ...v, ...change });
    mark(true);
    status("");
  };
  function input() {
    const payload = {
      ...v,
      Key: key,
      Clear: clear,
      Ready: undefined,
      HasKey: undefined,
    };
    return payload;
  }
  async function probe() {
    test(true);
    try {
      const ms = await api<number>("/admin/ai/test", {
        method: "POST",
        body: input(),
      });
      status("连接成功 · " + ms + " ms");
      void client.invalidateQueries({ queryKey: ["/admin/ai/usage"] });
    } catch (e) {
      status(message(e));
    } finally {
      test(false);
    }
  }
  const locked = busy || testing;
  return (
    <>
      <div className="min-w-0">
        <form
          id="models"
          onSubmit={(e) => {
            e.preventDefault();
            void run(async () => {
              await api("/admin/ai/settings", { method: "PUT", body: input() });
              set(undefined);
              secret("");
              remove(false);
              mark(false);
            });
          }}
        >
          <fieldset disabled={locked} className="agent-fields">
            <section className="panel">
              <h2>
                <PlugZap />
                模型服务
              </h2>
              {!v.Ready && (
                <p role="alert">
                  模型密钥加密不可用，请检查数据目录权限或
                  KNOWLEDGE_CORE_AI_ENCRYPTION_KEY 格式，修复后重启 API。
                </p>
              )}
              <label>
                OpenAI 兼容接口
                <input
                  type="url"
                  required
                  value={v.URL}
                  onChange={(e) => update({ URL: e.target.value })}
                />
              </label>
              {v.URL.startsWith("http:") && (
                <small>
                  HTTP
                  仅支持内网或本机地址。请确保服务器能解析并访问该地址，公网接口请使用
                  HTTPS。
                </small>
              )}
              <label>
                API Key
                <input
                  type="password"
                  autoComplete="new-password"
                  disabled={clear}
                  placeholder={
                    v.HasKey ? "已加密保存，留空保持不变" : "输入服务商密钥"
                  }
                  value={key}
                  onChange={(e) => {
                    secret(e.target.value);
                    update({});
                  }}
                />
              </label>
              {v.HasKey && (
                <label>
                  <input
                    type="checkbox"
                    checked={clear}
                    onChange={(e) => {
                      remove(e.target.checked);
                      secret("");
                      update(
                        e.target.checked ? { Summary: false, Chat: false } : {},
                      );
                    }}
                  />
                  清除密钥并关闭 AI 功能
                </label>
              )}
              {v.URL !== config.URL && v.HasKey && (
                <small>更换接口地址时需要重新输入密钥。</small>
              )}
              <div className="agent-row">
                <button
                  type="button"
                  disabled={clear || !v.Ready}
                  onClick={probe}
                >
                  {testing ? "测试中…" : "测试连接"}
                </button>
                <small role="status">{result}</small>
              </div>
            </section>
            {(["Summary", "Chat"] as const).map((k) => (
              <section className="panel" key={k}>
                <h2>
                  <Sparkles />
                  {k === "Chat" ? "公开站内问答" : "文章摘要"}
                  <span className="ml-auto">
                    <SettingSwitch
                      aria-label={
                        k === "Chat" ? "开启公开问答" : "开启文章摘要"
                      }
                      checked={v[k]}
                      disabled={clear || !v.Ready}
                      onCheckedChange={(on) => update({ [k]: on })}
                    />
                  </span>
                </h2>
                <label>
                  {k === "Chat" ? "对话模型" : "摘要模型"}
                  <input
                    placeholder="填写模型 ID"
                    value={v[`${k}Model`]}
                    required={v[k]}
                    onChange={(e) => update({ [k + "Model"]: e.target.value })}
                  />
                </label>
                {k === "Summary" ? (
                  <label>
                    摘要提示词
                    <textarea
                      rows={3}
                      placeholder="默认生成 100～200 字中文摘要"
                      value={v.Prompt}
                      onChange={(e) => update({ Prompt: e.target.value })}
                    />
                  </label>
                ) : (
                  <>
                    <small>
                      访客可基于已发布文章提问。用量按 UTC 自然日计算。
                    </small>
                    <div className="agent-grid">
                      {(["Minute", "Daily", "Total", "Output"] as const).map(
                        (n, i) => (
                          <label key={n}>
                            {
                              [
                                "每人每分钟",
                                "每人每天",
                                "全站每天",
                                "最大输出 Token",
                              ][i]
                            }
                            <input
                              type="number"
                              min={i === 3 ? 64 : 1}
                              max={[1000, 100000, 1000000, 8192][i]}
                              value={v[n] || ""}
                              required
                              onChange={(e) =>
                                update({ [n]: Number(e.target.value) })
                              }
                            />
                          </label>
                        ),
                      )}
                    </div>
                  </>
                )}
              </section>
            ))}
          </fieldset>
        </form>
      </div>
      <footer>
        {v.Version !== config.Version ? "设置已变更，请重新打开" : notice}
        <button
          className="solid"
          form="models"
          disabled={locked || v.Version !== config.Version || !draft}
        >
          保存 AI 设置
        </button>
      </footer>
    </>
  );
}
const noExpiry = 253402300799;
const defaultExpiry = () => Math.floor(Date.now() / 1000) + 30 * 86400;
type Grant = {
  Name: string;
  ID: string;
  Scopes: string;
  Expires: number;
  LastUsed: number;
};
type Info = { enabled: boolean; tokens: Grant[]; scopes: string[] };
const labels: Record<string, string> = {
  read: "读取数据",
  write: "草稿与分类标签",
  publish: "发布",
  withdraw: "撤回",
  delete: "永久删除",
  media: "上传与重命名",
  visibility: "媒体可见性与替换",
  comments: "评论审核",
  site: "站点设置",
  pages: "页面编辑",
  page_publish: "页面发布",
  summary: "生成摘要",
};
const when = (n: number) =>
  n ? new Date(n * 1000).toLocaleString() : "从未使用";
function Access({ mark }: Mark) {
  const info = useData<Info>("/admin/mcp/tokens");
  const { run, busy, notice } = useAction();
  const [form, edit] = useState<Grant>(),
    [token, show] = useState(""),
    [copied, copyStatus] = useState("");
  const previousExpiry = useRef<number | undefined>(undefined);
  const data = info.data;
  if (!data)
    return (
      <p className="notice">{info.error ? message(info.error) : "正在加载…"}</p>
    );
  const url = window.location.origin + "/api/v1/mcp",
    config =
      '[mcp_servers.knowledge_core]\nurl = "' +
      url +
      '"\nbearer_token_env_var = "KNOWLEDGE_CORE_MCP_TOKEN"';
  function copy(text: string) {
    void navigator.clipboard
      .writeText(text)
      .then(() => copyStatus("已复制"))
      .catch(() => copyStatus("请手动复制"));
  }
  function change(g?: Grant) {
    if (!g) previousExpiry.current = undefined;
    edit(g);
    mark(!!g);
    show("");
    copyStatus("");
  }
  function save(g: Grant, rotate = false) {
    void run(async () => {
      const value = await api<string>(
        "/admin/mcp/tokens" + (g.ID ? "/" + g.ID : ""),
        {
          method: g.ID ? "PUT" : "POST",
          body: {
            Name: g.Name,
            Scopes: g.Scopes.split(",").filter(Boolean),
            Expires: g.Expires,
            Rotate: rotate,
          },
        },
      );
      change();
      show(value);
    });
  }
  return (
    <div className="min-w-0">
      <fieldset disabled={busy} className="agent-fields mcp-fields">
        <section className="panel">
          <h2>
            <PlugZap />
            远程 MCP 服务
            <label className="ml-auto">
              <SettingSwitch
                checked={data.enabled}
                aria-label="远程 MCP 服务"
                onCheckedChange={(Enabled) => {
                  void run(() =>
                    api("/admin/mcp", { method: "PUT", body: { Enabled } }),
                  );
                }}
              />
              {data.enabled ? "已开启" : "已关闭"}
            </label>
          </h2>
          <div className="agent-row">
            <code title={url}>{url}</code>
            <button
              title="复制地址"
              aria-label="复制地址"
              onClick={() => copy(url)}
            >
              <Copy size={15} />
            </button>
          </div>
          <details>
            <summary>Codex 接入配置</summary>
            <pre>{config}</pre>
            <button onClick={() => copy(config)}>复制配置</button>
            <p>将令牌写入客户端环境变量，重启客户端后生效。</p>
          </details>
        </section>
        {notice}
        <small role="status">{copied}</small>
        {token && (
          <section className="panel">
            <h2>
              <KeyRound />
              请立即保存令牌
            </h2>
            <p>原文仅显示一次，关闭后无法再次查看。</p>
            <code>{token}</code>
            <div className="agent-row">
              <button className="solid" onClick={() => copy(token)}>
                复制令牌
              </button>
              <button onClick={() => show("")}>已保存，隐藏</button>
            </div>
          </section>
        )}
        {form ? (
          <form
            className="panel"
            onSubmit={(e) => {
              e.preventDefault();
              save(form);
            }}
          >
            <h2>
              <ShieldCheck />
              {form.ID ? "编辑授权" : "新建令牌"}
            </h2>
            <label>
              令牌名称
              <input
                required
                maxLength={40}
                placeholder="例如 Codex 工作站"
                value={form.Name}
                onChange={(e) => change({ ...form, Name: e.target.value })}
              />
            </label>
            <div className="expiry-row">
              <label>
                <SettingSwitch
                  checked={form.Expires === noExpiry}
                  onCheckedChange={(on) => {
                    if (on) previousExpiry.current = form.Expires;
                    change({
                      ...form,
                      Expires: on
                        ? noExpiry
                        : (previousExpiry.current ?? defaultExpiry()),
                    });
                  }}
                />
                无期限
              </label>
              {form.Expires === noExpiry ? (
                <small>不会自动到期，可随时撤销或重新生成。</small>
              ) : (
                <label>
                  到期时间（UTC）
                  <input
                    type="datetime-local"
                    required
                    value={new Date(form.Expires * 1000)
                      .toISOString()
                      .slice(0, 16)}
                    onChange={(e) => {
                      if (e.target.value)
                        change({
                          ...form,
                          Expires: Date.parse(e.target.value + "Z") / 1000,
                        });
                    }}
                  />
                </label>
              )}
            </div>
            <div className="agent-row">
              {[
                ["只读", "read"],
                ["内容编辑", "read,write,media,summary"],
                ["内容管理", data.scopes.join(",")],
              ].map(([name, Scopes]) => (
                <button
                  type="button"
                  key={name}
                  aria-pressed={Scopes === form.Scopes}
                  onClick={() => change({ ...form, Scopes })}
                >
                  {name}
                </button>
              ))}
            </div>
            <div className="agent-grid mcp-scopes">
              {data.scopes.map((k) => {
                const list = form.Scopes.split(",").filter(Boolean);
                return (
                  <label key={k}>
                    <input
                      type="checkbox"
                      checked={list.includes(k)}
                      onChange={(e) =>
                        change({
                          ...form,
                          Scopes: (e.target.checked
                            ? [...list, k]
                            : list.filter((s) => s !== k)
                          ).join(","),
                        })
                      }
                    />
                    {labels[k]}
                  </label>
                );
              })}
            </div>
            <div className="agent-row">
              <button type="button" onClick={() => change()}>
                取消
              </button>
              <button className="solid" disabled={!form.Scopes}>
                {form.ID ? "保存授权" : "生成令牌"}
              </button>
            </div>
          </form>
        ) : (
          <section className="panel">
            <h2>
              <KeyRound />
              访问令牌
              <button
                disabled={!!token}
                className="solid ml-auto"
                onClick={() =>
                  change({
                    Name: "",
                    ID: "",
                    Scopes: "read",
                    Expires: defaultExpiry(),
                    LastUsed: 0,
                  })
                }
              >
                新建令牌
              </button>
            </h2>
            {!data.tokens.length && <p>暂无令牌。建议为每个客户端单独授权。</p>}
            {data.tokens.map((g) => (
              <div className="agent-item" key={g.ID}>
                <strong>{g.Name}</strong> <small>密钥 ID · {g.ID}</small>
                <p>
                  {g.Scopes.split(",")
                    .map((k) => labels[k])
                    .join(" · ")}
                </p>
                <small>
                  {g.Expires === noExpiry
                    ? "无期限"
                    : "到期 " + when(g.Expires)}{" "}
                  · 最近使用 {when(g.LastUsed)}
                </small>
                <div className="agent-row">
                  <button disabled={!!token} onClick={() => change(g)}>
                    编辑
                  </button>
                  <button
                    disabled={!!token}
                    onClick={async () => {
                      if (await ask("重新生成后原令牌立即失效，确定继续？"))
                        save(g, true);
                    }}
                  >
                    重新生成
                  </button>
                  <button
                    className="text-destructive"
                    onClick={async () => {
                      if (await ask("确定撤销这个访问令牌？"))
                        void run(() =>
                          api("/admin/mcp/tokens/" + g.ID, {
                            method: "DELETE",
                          }),
                        );
                    }}
                  >
                    撤销
                  </button>
                </div>
              </div>
            ))}
          </section>
        )}
      </fieldset>
    </div>
  );
}
export function Summary({
  title,
  body,
  current,
  apply,
}: {
  title: string;
  body: string;
  current: string;
  apply: (s: string) => void;
}) {
  const { data } = useData<Config>("/admin/ai/settings");
  const [preview, set] = useState<{
      text: string;
      body: string;
      title: string;
      current: string;
    }>(),
    [busy, wait] = useState(false),
    [error, fail] = useState("");
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  if (!data?.Summary || !data.Ready || !data.HasKey) return null;
  async function generate() {
    const abort = new AbortController();
    controller.current = abort;
    wait(true);
    fail("");
    try {
      const text = await api<string>("/admin/ai/summary", {
        method: "POST",
        body: { Title: title, Body: body },
        signal: abort.signal,
      });
      if (!abort.signal.aborted) set({ text, body, title, current });
    } catch (e) {
      if (!abort.signal.aborted) fail(message(e));
    } finally {
      wait(false);
    }
  }
  const stale =
    preview &&
    (preview.body !== body ||
      preview.title !== title ||
      preview.current !== current);
  return (
    <div className="summary-ai">
      <small>生成时将标题和正文前 32000 字发送给模型服务。</small>
      {preview && <p>{preview.text}</p>}
      {stale && <small>文章内容已变化，请重新生成。</small>}
      {error && <p role="alert">{error}</p>}
      <div className="agent-row">
        <button
          type="button"
          disabled={busy || !body.trim()}
          onClick={generate}
        >
          <Sparkles size={15} />
          {busy ? "生成中…" : preview ? "重新生成" : "AI 生成摘要"}
        </button>
        {(busy || preview) && (
          <button
            type="button"
            onClick={() => {
              controller.current?.abort();
              set(undefined);
            }}
          >
            取消
          </button>
        )}
        {preview && (
          <button
            type="button"
            className="solid"
            disabled={busy || stale}
            onClick={() => {
              apply(preview.text);
              set(undefined);
            }}
          >
            应用摘要
          </button>
        )}
      </div>
    </div>
  );
}
