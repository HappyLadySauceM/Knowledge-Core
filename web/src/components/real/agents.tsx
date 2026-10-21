"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { KnowledgeSkill } from "@/lib/api/knowledge";
import type { AgentConfiguration, ModelConnection } from "@/lib/api/types";
import { useGuard } from "../providers";
import { Button } from "../ui/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../ui/sheet";
import { Badge } from "../ui/badge";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "../ui/card";
import { Bot, PlugZap, KeyRound } from "lucide-react";
const input =
  "mt-2 w-full rounded-lg border border-input bg-background px-3 py-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/20";
function useAgentRows(organization: string | undefined) {
  return useInfiniteQuery({
    queryKey: ["agents", organization],
    initialPageParam: 0,
    enabled: !!organization,
    queryFn: ({ signal, pageParam }) =>
      api<AgentConfiguration[]>(
        organizationPath(organization!) +
          `/agents?offset=${pageParam}&limit=50`,
        { signal },
      ),
    getNextPageParam: (last, pages) =>
      last.length === 50 ? pages.length * 50 : undefined,
  });
}
export function AgentRoster({ organization }: { organization: string }) {
  const q = useAgentRows(organization);
  return (
    <section className="space-y-3 rounded border p-4">
      <h2 className="font-semibold">独立 Agent</h2>
      <p className="text-sm text-muted-foreground">
        不持有人类账号、成员角色或所有权；操作须另行明确委托。
      </p>
      {q.isPending ? (
        <p>读取中…</p>
      ) : q.error ? (
        <p role="alert">{message(q.error)}</p>
      ) : q.data.pages.flat().length === 0 ? (
        <p>尚未配置 Agent。</p>
      ) : (
        <ul>
          {q.data.pages.flat().map((a) => (
            <li key={a.id} className="border-b py-2">
              {a.name} · {a.enabled ? "启用" : "停用"} · {a.duty}
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage && (
        <Button
          onClick={() => q.fetchNextPage()}
          disabled={q.isFetchingNextPage}
        >
          更多 Agent
        </Button>
      )}
    </section>
  );
}
type Editing =
  | { kind: "connection"; value: ModelConnection | null }
  | { kind: "agent"; value: AgentConfiguration | null };
export function Agents() {
  const { organization } = useOrganization(),
    client = useQueryClient(),
    guard = useGuard(),
    [dirty, setDirty] = useState(false),
    [editing, setEditing] = useState<Editing | null>(null),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    [busy, setBusy] = useState(false);
  const manage =
    organization?.role === "owner" || organization?.role === "admin";
  const agents = useAgentRows(organization?.id),
    connections = useInfiniteQuery({
      queryKey: ["connections", organization?.id],
      initialPageParam: 0,
      enabled: !!organization && manage,
      queryFn: ({ signal, pageParam }) =>
        api<ModelConnection[]>(
          organizationPath(organization!.id) +
            `/model-connections?offset=${pageParam}&limit=50`,
          { signal },
        ),
      getNextPageParam: (last, pages) =>
        last.length === 50 ? pages.length * 50 : undefined,
    });
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [guard, dirty]);
  if (!organization) return <p>请登录并加入组织。</p>;
  const org = organization.id,
    conns = connections.error ? [] : (connections.data?.pages.flat() ?? []),
    rows = agents.error ? [] : (agents.data?.pages.flat() ?? []);
  function edit(next: Editing | null) {
    if (!guard.canLeave()) return;
    setDirty(false);
    setEditing(next);
    setError("");
    setStatus("");
  }
  async function saved() {
    setDirty(false);
    setEditing(null);
    setStatus("配置已保存。");
    await Promise.all([
      client.invalidateQueries({ queryKey: ["agents", org] }),
      client.invalidateQueries({ queryKey: ["connections", org] }),
    ]);
  }
  async function reload() {
    if (!editing || !guard.canLeave()) return;
    const kind = editing.kind,
      id = editing.value?.id;
    if (!id) {
      edit(null);
      return;
    }
    setDirty(false);
    setEditing(null);
    if (kind === "connection") {
      const result = await connections.refetch();
      const row = result.data?.pages.flat().find((v) => v.id === id);
      if (row) setEditing({ kind, value: row });
    } else {
      const result = await agents.refetch();
      const row = result.data?.pages.flat().find((v) => v.id === id);
      if (row) setEditing({ kind, value: row });
    }
  }
  async function remove(c: ModelConnection) {
    if (!window.confirm(`删除连接「${c.name}」？被 Agent 引用时后端会拒绝。`))
      return;
    setBusy(true);
    setError("");
    try {
      await api(organizationPath(org) + `/model-connections/${c.id}`, {
        method: "DELETE",
        body: { expected_version: c.version },
      });
      await saved();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  async function check(c: ModelConnection) {
    setBusy(true);
    setError("");
    setStatus("");
    try {
      const v = await api<{ message: string }>(
        organizationPath(org) + `/model-connections/${c.id}/check`,
        { method: "POST", body: { model: c.models[0] } },
      );
      setStatus(`真实模型响应：${v.message}`);
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="space-y-6">
      <h1 className="flex items-center gap-3 text-2xl font-semibold">
        <Bot className="size-6 text-primary" aria-hidden="true" />
        Agent 与模型连接
      </h1>
      <p className="max-w-3xl text-sm leading-7 text-muted-foreground">
        配置持久保存。模型调用由服务端加密凭据和部署出站策略约束；Skill
        按当前可读权限选择，任务与回复使用固定版本。
      </p>
      {(error || agents.error || (manage && connections.error)) && (
        <p role="alert">
          {error || message(agents.error || connections.error)}
        </p>
      )}
      {status && <p role="status">{status}</p>}
      {manage && (
        <Card>
          <CardHeader className="items-center">
            <h2 className="flex items-center gap-2 font-semibold">
              <PlugZap
                className="size-5 text-muted-foreground"
                aria-hidden="true"
              />
              模型连接
            </h2>
            <Button onClick={() => edit({ kind: "connection", value: null })}>
              新建连接
            </Button>
          </CardHeader>
          <CardContent className="space-y-6">
            {connections.isPending ? (
              <p>读取中…</p>
            ) : conns.length === 0 ? (
              <p>尚无模型连接，不会使用演示模型。</p>
            ) : (
              <ul className="space-y-3">
                {conns.map((c) => (
                  <li
                    key={c.id}
                    className="flex flex-wrap items-center gap-2 border-b pb-3"
                  >
                    <div className="mr-auto min-w-0">
                      <strong className="break-words">{c.name}</strong>
                      <p className="break-all text-sm">
                        {c.protocol} · {c.base_url} · v{c.version} ·{" "}
                        {c.key_configured ? "密钥已配置" : "无密钥"}
                      </p>
                      <p className="break-words text-sm text-muted-foreground">
                        {c.models.join(", ")}
                      </p>
                    </div>
                    <Button
                      variant="outline"
                      onClick={() => edit({ kind: "connection", value: c })}
                    >
                      编辑连接 {c.name}
                    </Button>
                    <Button
                      variant="secondary"
                      disabled={busy}
                      onClick={() => check(c)}
                    >
                      验证连接 {c.name}
                    </Button>
                    <Button
                      variant="ghost"
                      className="text-destructive"
                      disabled={busy}
                      onClick={() => remove(c)}
                    >
                      删除连接 {c.name}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
            {connections.hasNextPage && (
              <Button
                disabled={connections.isFetchingNextPage}
                onClick={() => connections.fetchNextPage()}
              >
                更多连接
              </Button>
            )}
          </CardContent>
        </Card>
      )}
      <Card>
        <CardHeader className="items-center">
          <h2 className="font-semibold">独立 Agent 配置</h2>
          {manage && (
            <Button onClick={() => edit({ kind: "agent", value: null })}>
              新建 Agent
            </Button>
          )}
        </CardHeader>
        <CardContent className="space-y-6">
          {agents.isPending ? (
            <p>读取中…</p>
          ) : rows.length === 0 ? (
            <p>尚无 Agent。</p>
          ) : (
            <ul className="space-y-3">
              {rows.map((a) => (
                <li
                  key={a.id}
                  className="flex flex-wrap items-center gap-2 border-b pb-3"
                >
                  <div className="mr-auto min-w-0 space-y-2">
                    <strong className="break-words">{a.name}</strong>{" "}
                    <Badge variant="outline">
                      {a.enabled ? "启用" : "停用"}
                    </Badge>{" "}
                    <span className="text-xs text-muted-foreground">
                      v{a.version}
                    </span>
                    <p className="text-sm">
                      {a.duty} · {a.model}
                    </p>
                  </div>
                  {manage && (
                    <Button
                      variant="outline"
                      onClick={() => edit({ kind: "agent", value: a })}
                    >
                      编辑 Agent {a.name}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
          {agents.hasNextPage && (
            <Button
              disabled={agents.isFetchingNextPage}
              onClick={() => agents.fetchNextPage()}
            >
              更多 Agent
            </Button>
          )}
        </CardContent>
      </Card>
      <Sheet
        open={manage && !!editing}
        onOpenChange={(open) => {
          if (!open) edit(null);
        }}
      >
        <SheetContent
          side="right"
          className="w-full min-w-0 gap-0 overflow-y-auto p-0 sm:max-w-2xl"
        >
          <SheetHeader className="sticky top-0 z-10 border-b bg-background/95 p-6 pr-14 backdrop-blur">
            <SheetTitle>配置编辑</SheetTitle>
            <SheetDescription>
              连接、模型与 Skill
              仅影响明确委托；保存时校验基础版本，密钥只写入、不回显。
            </SheetDescription>
          </SheetHeader>
          {manage && editing && (
            <section className="space-y-6 p-6 sm:p-8">
              <div className="space-y-4">
                <h2 className="text-lg font-semibold">
                  {editing.value ? "编辑" : "新建"}
                  {editing.kind === "agent" ? " Agent" : "连接"}
                </h2>
                <div className="flex flex-wrap gap-2">
                  <Button variant="outline" onClick={reload}>
                    丢弃本地并重新载入配置
                  </Button>
                  <Button variant="ghost" onClick={() => edit(null)}>
                    关闭配置
                  </Button>
                </div>
              </div>
              {editing.kind === "connection" ? (
                <ConnectionEditor
                  key={`connection-${editing.value?.id ?? "new"}-${editing.value?.version ?? 0}`}
                  organization={org}
                  value={editing.value}
                  onDirty={() => setDirty(true)}
                  onSaved={saved}
                />
              ) : (
                <AgentEditor
                  key={`agent-${editing.value?.id ?? "new"}-${editing.value?.version ?? 0}`}
                  organization={org}
                  value={editing.value}
                  connections={conns}
                  onDirty={() => setDirty(true)}
                  onSaved={saved}
                />
              )}
            </section>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
function ConnectionEditor({
  organization,
  value,
  onDirty,
  onSaved,
}: {
  organization: string;
  value: ModelConnection | null;
  onDirty: () => void;
  onSaved: () => Promise<void>;
}) {
  const [pending, setPending] = useState(false),
    [error, setError] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget,
      data = new FormData(form);
    setPending(true);
    setError("");
    try {
      await api(
        organizationPath(organization) +
          "/model-connections" +
          (value ? `/${value.id}` : ""),
        {
          method: value ? "PATCH" : "POST",
          body: {
            name: data.get("name"),
            protocol: data.get("protocol"),
            base_url: data.get("base_url"),
            models: String(data.get("models"))
              .split(/[,\n]/)
              .map((v) => v.trim())
              .filter(Boolean),
            api_key: data.get("api_key"),
            expected_version: value?.version ?? 0,
          },
        },
      );
      form.reset();
      await onSaved();
    } catch (e) {
      setError(message(e) + " 本地配置仍保留；版本冲突请重新载入后合并。 ");
    } finally {
      setPending(false);
    }
  }
  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>模型服务配置</CardTitle>
          <CardDescription>
            配置版本 v{value?.version ?? 0} · 协议、端点与凭据独立分区。
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} onChange={onDirty} className="space-y-6">
          <fieldset className="space-y-5">
            <legend className="mb-4 font-semibold">连接与协议</legend>
            <label className="block">
              连接名称
              <input
                className={input}
                name="name"
                required
                maxLength={200}
                defaultValue={value?.name}
              />
            </label>
            <label className="block">
              协议
              <select
                className={input}
                name="protocol"
                defaultValue={value?.protocol ?? "openai"}
              >
                <option value="openai">OpenAI 兼容</option>
                <option value="anthropic">Anthropic</option>
                <option value="gemini">Gemini</option>
              </select>
            </label>
            <label className="block">
              服务端点
              <input
                className={input}
                name="base_url"
                type="url"
                required
                defaultValue={value?.base_url}
                placeholder="https://api.openai.com/v1"
              />
            </label>
            <p className="text-sm text-muted-foreground">
              OpenAI 通常包含 /v1；Anthropic/Gemini 填服务根地址。默认仅 HTTPS
              公网；本机/内网必须由部署精确放行，不接受元数据地址。
            </p>
            <label className="block">
              模型 ID（每行一个或逗号分隔）
              <textarea
                className={input}
                name="models"
                required
                defaultValue={value?.models.join("\n")}
              />
            </label>
          </fieldset>
          <fieldset className="space-y-5 rounded-xl border bg-muted/20 p-5">
            <legend className="flex items-center gap-2 px-2 font-semibold">
              <KeyRound className="size-4" aria-hidden="true" />
              凭据保护
            </legend>
            <label className="block">
              API 密钥
              <input
                className={input}
                name="api_key"
                type="password"
                autoComplete="new-password"
                maxLength={8192}
                placeholder={
                  value?.key_configured
                    ? "已配置；留空保留"
                    : "可留空用于不鉴权的本地服务"
                }
              />
            </label>
            <p className="text-sm">
              密钥不返回浏览器。新密钥需要部署专用主密钥；留空保留既有凭据。
            </p>
          </fieldset>
          {error && <p role="alert">{error}</p>}
          <Button disabled={pending} type="submit">
            {pending ? "保存中…" : "保存连接"}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
function AgentEditor({
  organization,
  value,
  connections,
  onDirty,
  onSaved,
}: {
  organization: string;
  value: AgentConfiguration | null;
  connections: ModelConnection[];
  onDirty: () => void;
  onSaved: () => Promise<void>;
}) {
  const [connectionID, setConnectionID] = useState(
      value?.connection_id ?? connections[0]?.id ?? "",
    ),
    [pending, setPending] = useState(false),
    [error, setError] = useState("");
  const [skillIDs, setSkillIDs] = useState<string[]>(value?.skill_ids ?? []);
  const skillRows = useInfiniteQuery({
    queryKey: ["agent-skill-options", organization],
    initialPageParam: 0,
    queryFn: ({ signal, pageParam }) =>
      api<KnowledgeSkill[]>(
        organizationPath(organization) +
          `/knowledge/skills?status=active&offset=${pageParam}&limit=50`,
        { signal },
      ),
    getNextPageParam: (last, pages) =>
      last.length === 50 ? pages.length * 50 : undefined,
  });
  const choices = skillRows.error ? [] : (skillRows.data?.pages.flat() ?? []);
  const selected = connections.find((c) => c.id === connectionID);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError("");
    try {
      await api(
        organizationPath(organization) +
          "/agents" +
          (value ? `/${value.id}` : ""),
        {
          method: value ? "PATCH" : "POST",
          body: {
            name: data.get("name"),
            duty: data.get("duty"),
            prompt: data.get("prompt"),
            connection_id: connectionID,
            model: data.get("model"),
            enabled: data.get("enabled") === "on",
            skill_ids: skillIDs,
            expected_version: value?.version ?? 0,
          },
        },
      );
      await onSaved();
    } catch (e) {
      setError(message(e) + " 本地配置仍保留；版本冲突请重新载入后合并。");
    } finally {
      setPending(false);
    }
  }
  return (
    <form onSubmit={submit} onChange={onDirty} className="space-y-5">
      <fieldset className="space-y-5">
        <legend className="mb-4 font-semibold">身份与职责</legend>
        <label className="block">
          Agent 名称
          <input
            className={input}
            name="name"
            required
            maxLength={100}
            defaultValue={value?.name}
          />
        </label>
        <label className="block">
          职责
          <input
            className={input}
            name="duty"
            maxLength={1000}
            defaultValue={value?.duty}
          />
        </label>
        <label className="block">
          提示词
          <textarea
            className={input}
            name="prompt"
            required
            maxLength={16000}
            rows={5}
            defaultValue={value?.prompt}
          />
        </label>
      </fieldset>
      <fieldset className="space-y-5 border-t pt-5">
        <legend className="pr-3 font-semibold">执行配置</legend>
        <label className="block">
          连接
          <select
            className={input}
            value={connectionID}
            required
            onChange={(e) => setConnectionID(e.target.value)}
          >
            {!selected && (
              <option value={connectionID}>请先载入并选择连接</option>
            )}
            {connections.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        <label className="block">
          模型
          <select
            className={input}
            name="model"
            required
            key={connectionID}
            defaultValue={
              value?.connection_id === connectionID
                ? value.model
                : selected?.models[0]
            }
          >
            {selected?.models.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </select>
        </label>
        <label className="flex gap-2">
          <input
            name="enabled"
            type="checkbox"
            defaultChecked={value?.enabled ?? true}
          />
          启用 Agent
        </label>
        <p className="text-sm">
          不授予人类角色或隐式工具权限。只使用已选择且当前可读的
          Skill；每次执行固定 Skill 与知识修订，来源撤权或停用会阻断执行。
        </p>
      </fieldset>
      <fieldset className="space-y-3 rounded-xl border bg-muted/20 p-5">
        <legend className="px-2 font-semibold">启用 Skill（最多 10 项）</legend>
        {skillRows.isPending && <p role="status">正在读取 Skill…</p>}
        {skillRows.error && <p role="alert">{message(skillRows.error)}</p>}
        {choices.map((s) => (
          <label key={s.id} className="flex gap-2">
            <input
              type="checkbox"
              aria-label={`启用 Skill ${s.name}`}
              checked={skillIDs.includes(s.id)}
              disabled={!skillIDs.includes(s.id) && skillIDs.length >= 10}
              onChange={(e) => {
                onDirty();
                setSkillIDs(
                  e.target.checked
                    ? [...skillIDs, s.id]
                    : skillIDs.filter((id) => id !== s.id),
                );
              }}
            />
            {s.name} · v{s.revision}
          </label>
        ))}
        {skillIDs
          .filter((id) => !choices.some((s) => s.id === id))
          .map((id) => (
            <label key={id} className="flex gap-2">
              <input
                type="checkbox"
                checked
                onChange={() => {
                  onDirty();
                  setSkillIDs(skillIDs.filter((v) => v !== id));
                }}
              />
              已配置、尚未载入或当前不可用的 Skill：{id}
            </label>
          ))}
        {skillRows.hasNextPage && (
          <Button
            type="button"
            disabled={skillRows.isFetchingNextPage}
            onClick={() => skillRows.fetchNextPage()}
          >
            加载更多 Skill
          </Button>
        )}
        {!skillRows.isPending && !skillRows.error && choices.length === 0 && (
          <p>暂无可读的启用 Skill。</p>
        )}
      </fieldset>
      {error && <p role="alert">{error}</p>}
      <Button disabled={pending || !selected} type="submit">
        {pending ? "保存中…" : "保存 Agent"}
      </Button>
    </form>
  );
}
