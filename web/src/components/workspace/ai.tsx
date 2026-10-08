"use client";
import { useState } from "react";
import {
  Bot,
  CheckCircle2,
  ListTodo,
  MessageSquare,
  Plus,
  Send,
  ShieldCheck,
} from "lucide-react";
import { SafeLink, useDemo } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Badge } from "../ui/badge";
import { taskStates } from "@/lib/demo/workspace-store";
import type { Agent, Conversation } from "@/lib/demo/types";
import {
  Avatar,
  Checks,
  Field,
  ListPager,
  Modal,
  ModuleEmpty,
  ModulePage,
  Panel,
  Selection,
  useAction,
} from "./common";

export function TaskLauncher({
  articleId = "",
  conversationId = "",
  agentId = "",
  disabled = false,
}: {
  articleId?: string;
  conversationId?: string;
  agentId?: string;
  disabled?: boolean;
}) {
  const { state, store } = useDemo(),
    action = useAction();
  const [open, setOpen] = useState(false),
    [title, setTitle] = useState(""),
    [instruction, setInstruction] = useState(""),
    [agent, setAgent] = useState(agentId),
    [article, setArticle] = useState(articleId),
    [files, setFiles] = useState<string[]>([]),
    [result, setResult] = useState("");
  const conversation = state.conversations.find((c) => c.id === conversationId);
  const agents = state.members.filter(
    (m) =>
      m.kind === "agent" &&
      m.status === "active" &&
      (!conversation || conversation.members.includes(m.id)),
  );
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={disabled}
        onClick={() => {
          setAgent(agentId || agents[0]?.id || "");
          setArticle(articleId || conversation?.article || "");
          setFiles(
            conversation?.files.filter((id) =>
              state.assets.some((a) => a.id === id && store.canReadAsset(a)),
            ) || [],
          );
          action.setMessage("");
          setOpen(true);
        }}
      >
        <ListTodo className="size-4" />
        分派任务
      </Button>
      <Modal
        title="明确分派一个任务"
        description="每个任务指定一个负责 Agent；同一会话可以分别给多个 Agent 分派任务。结果不会自动发布。"
        open={open}
        onClose={() => setOpen(false)}
      >
        <div className="space-y-4">
          <Field label="任务标题">
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="例如：补充协作案例"
            />
          </Field>
          <Field label="任务说明">
            <Textarea
              value={instruction}
              onChange={(e) => setInstruction(e.target.value)}
              placeholder="说明写作目标、约束和预期结果"
            />
          </Field>
          <Selection
            label="负责 Agent"
            value={agent}
            onChange={setAgent}
            options={[
              { value: "", label: "选择一个 Agent" },
              ...agents.map((a) => ({ value: a.id, label: a.name })),
            ]}
          />
          <Selection
            label="目标文章"
            value={article}
            onChange={setArticle}
            options={[
              { value: "", label: "生成一篇新草稿" },
              ...state.articles
                .filter((a) => store.canReadArticle(a))
                .map((a) => ({
                  value: a.id,
                  label: `${a.title} · v${a.revision}`,
                })),
            ]}
          />
          <Checks
            label="任务素材"
            values={files}
            onChange={setFiles}
            options={state.assets
              .filter((a) => a.status === "ready" && store.canReadAsset(a))
              .map((a) => ({ id: a.id, name: a.name }))}
          />
          <p className="rounded-lg bg-muted p-3 text-xs leading-6">
            现有文章产出修改提案，新文章产出草稿。Agent
            的文章、素材和工具范围将在执行时再次检查。
          </p>
          {action.message && (
            <p role="status" className="text-sm">
              {action.message}
            </p>
          )}
          {result && (
            <p className="text-xs">
              <SafeLink
                href="/workspace/ai/tasks"
                className="text-primary underline"
                onNavigate={() => setOpen(false)}
              >
                查看已分派任务
              </SafeLink>
            </p>
          )}
          <Button
            disabled={action.busy || !agent}
            onClick={async () => {
              await action.run(() => {
                const id = store.createTask({
                  title,
                  instruction,
                  agent,
                  article,
                  files,
                  conversation: conversationId,
                });
                setResult(id);
              }, "任务已分派，可以继续讨论或到任务页查看结果。");
            }}
          >
            确认分派
          </Button>
        </div>
      </Modal>
    </>
  );
}

export function AIPage() {
  const { state, store } = useDemo(),
    action = useAction();
  const [selected, setSelected] = useState("conversation-editorial"),
    [query, setQuery] = useState(""),
    [drafts, setDrafts] = useState<Record<string, string>>({}),
    [mentions, setMentions] = useState<Record<string, string[]>>({}),
    [editing, setEditing] = useState<Omit<Conversation, "messages"> | null>(
      null,
    );
  const [showConversations, setShowConversations] = useState(false),
    [showContext, setShowContext] = useState(false);
  const conversations =
    state.scenario === "empty"
      ? []
      : state.conversations.filter(
          (c) => c.members.includes(state.actorId) && c.name.includes(query),
        );
  const current =
    conversations.find((c) => c.id === selected) ?? conversations[0];
  const contextArticle = state.articles.find(
    (a) => a.id === current?.article && store.canReadArticle(a),
  );
  const currentMentions = current ? (mentions[current.id] ?? []) : [];
  function editConversation(c: Conversation) {
    setEditing({
      id: c.id,
      name: c.name,
      members: [...c.members],
      article: c.article,
      files: [...c.files],
    });
  }
  async function send() {
    if (!current) return;
    const id = current.id,
      captured = drafts[id] ?? "";
    if (
      await action.run(
        () => store.sendMessage(id, captured, mentions[id] ?? []),
        "消息已发送；仅被提及的 Agent 生成模拟回复。",
      )
    ) {
      setDrafts((old) => ({
        ...old,
        [id]: old[id] === captured ? "" : old[id],
      }));
      setMentions((old) => ({ ...old, [id]: [] }));
    }
  }
  function toggleMention(id: string) {
    if (!current) return;
    setMentions({
      ...mentions,
      [current.id]: currentMentions.includes(id)
        ? currentMentions.filter((value) => value !== id)
        : [...currentMentions, id],
    });
  }
  return (
    <ModulePage
      title="AI 协作"
      description="让讨论有共同的上下文，让每个 Agent 的职责和产出清楚可见。普通机器人消息不会唤醒其他机器人。"
      message={action.message}
      actions={
        <>
          <Button
            size="sm"
            variant="outline"
            className="lg:hidden"
            aria-expanded={showConversations}
            onClick={() => setShowConversations(!showConversations)}
          >
            会话列表
          </Button>
          <Button
            size="sm"
            variant="outline"
            className="xl:hidden"
            aria-expanded={showContext}
            onClick={() => setShowContext(!showContext)}
          >
            查看上下文
          </Button>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                id: crypto.randomUUID(),
                name: "",
                members: [state.actorId],
                article: "",
                files: [],
              })
            }
          >
            <Plus className="size-4" />
            新建会话
          </Button>
        </>
      }
    >
      <div className="grid min-w-0 gap-4 lg:grid-cols-[210px_minmax(0,1fr)] xl:grid-cols-[210px_minmax(0,1fr)_250px]">
        <div className={showConversations ? "block" : "hidden lg:block"}>
          <Panel title="组织会话">
            <Field label="搜索会话">
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="会话名称"
              />
            </Field>
            <div className="mt-4 space-y-2">
              {conversations.map((c) => (
                <button
                  key={c.id}
                  className={`w-full rounded-lg border p-3 text-left ${current?.id === c.id ? "border-primary/30 bg-accent" : "hover:bg-muted"}`}
                  onClick={() => {
                    setSelected(c.id);
                    setShowConversations(false);
                  }}
                >
                  <MessageSquare className="mb-2 size-4 text-primary" />
                  <span className="block text-xs font-semibold">{c.name}</span>
                  <span
                    className={`mt-2 block text-[10px] ${current?.id === c.id ? "text-accent-foreground" : "text-muted-foreground"}`}
                  >
                    {c.members.length} 位成员 ·{" "}
                    {
                      c.members.filter((id) =>
                        state.agents.some((a) => a.id === id),
                      ).length
                    }{" "}
                    个 Agent
                  </span>
                </button>
              ))}
            </div>
          </Panel>
        </div>
        {!current ? (
          <ModuleEmpty title="还没有协作会话" />
        ) : (
          <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
            <header className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
              <div>
                <h2 className="text-sm font-semibold">{current.name}</h2>
                <p className="mt-1 text-[10px] text-muted-foreground">
                  多人、多 Agent · 合成数据
                </p>
              </div>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  editConversation(current);
                }}
              >
                成员与上下文
              </Button>
            </header>
            <div
              role="log"
              aria-label="会话消息"
              aria-live="polite"
              tabIndex={0}
              className="h-[420px] space-y-5 overflow-y-auto p-4 sm:p-5"
            >
              {current.messages.map((message) => {
                const member = state.members.find(
                  (m) => m.id === message.author,
                );
                return (
                  <div key={message.id} className="flex items-start gap-3">
                    <Avatar member={member} />
                    <div className="min-w-0 flex-1">
                      <div className="mb-2 flex flex-wrap items-center gap-2">
                        <span className="text-xs font-semibold">
                          {member?.name ?? "历史成员"}
                        </span>
                        <Badge variant="secondary" className="text-[10px]">
                          {member?.kind === "agent" ? "Agent" : "人类"}
                        </Badge>
                        {member?.status !== "active" && (
                          <span className="text-[10px] text-muted-foreground">
                            已停用／移除
                          </span>
                        )}
                      </div>
                      {message.mentions.length > 0 && (
                        <p className="mb-1 text-xs text-primary">
                          {message.mentions
                            .map(
                              (id) =>
                                `@${state.members.find((m) => m.id === id)?.name}`,
                            )
                            .join(" ")}
                        </p>
                      )}
                      <p className="whitespace-pre-wrap rounded-lg bg-muted/60 px-3 py-3 text-sm leading-7">
                        {message.body}
                      </p>
                      {message.status === "replying" && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() =>
                            action.run(
                              () => store.stopReply(current.id, message.id),
                              "已停止模拟回复。",
                            )
                          }
                        >
                          停止生成
                        </Button>
                      )}
                      {["failed", "cancelled"].includes(message.status) && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() =>
                            action.run(() =>
                              store.retryReply(current.id, message.id),
                            )
                          }
                        >
                          重试回复
                        </Button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
            <div className="space-y-3 border-t p-4">
              <div>
                <p className="mb-2 text-[11px] text-muted-foreground">
                  @ 提及成员 · 选中的 Agent 会各自回复
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {current.members
                    .map((id) => state.members.find((m) => m.id === id))
                    .filter(
                      (m) =>
                        m && m.id !== state.actorId && m.status === "active",
                    )
                    .map((m) => (
                      <Button
                        key={m!.id}
                        size="sm"
                        aria-pressed={currentMentions.includes(m!.id)}
                        variant={
                          currentMentions.includes(m!.id)
                            ? "default"
                            : "outline"
                        }
                        className="h-7 text-[11px]"
                        onClick={() => toggleMention(m!.id)}
                      >
                        @{m!.name}
                      </Button>
                    ))}
                </div>
              </div>
              <Field label="协作消息">
                <Textarea
                  rows={3}
                  value={drafts[current.id] ?? ""}
                  onChange={(e) =>
                    setDrafts({ ...drafts, [current.id]: e.target.value })
                  }
                  placeholder="写下问题，选择需要参与的 Agent…"
                />
              </Field>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <TaskLauncher conversationId={current.id} />
                <Button
                  size="sm"
                  disabled={!drafts[current.id]?.trim() || action.busy}
                  onClick={send}
                >
                  <Send className="size-3.5" />
                  发送消息
                </Button>
              </div>
            </div>
          </section>
        )}
        {current && (
          <div
            className={`space-y-4 lg:col-span-2 xl:col-span-1 ${showContext ? "block" : "hidden xl:block"}`}
          >
            <Panel title="会话成员">
              <div className="space-y-3">
                {current.members
                  .map((id) => state.members.find((m) => m.id === id))
                  .filter(Boolean)
                  .map((m) => (
                    <div className="flex gap-2" key={m!.id}>
                      <Avatar member={m} />
                      <div className="min-w-0">
                        <p className="text-xs font-medium">{m!.name}</p>
                        <p className="mt-1 text-[10px] text-muted-foreground">
                          {m!.kind === "agent"
                            ? "Agent · " +
                              (state.agents.find((a) => a.id === m!.id)?.duty ??
                                "")
                            : "组织成员"}
                        </p>
                      </div>
                    </div>
                  ))}
              </div>
            </Panel>
            <Panel title="文章与素材">
              {contextArticle ? (
                <SafeLink
                  href={`/workspace/articles/${contextArticle.id}`}
                  className="text-xs font-medium text-primary underline"
                >
                  {contextArticle.title} · v{contextArticle.revision}
                </SafeLink>
              ) : (
                <p className="text-xs text-muted-foreground">
                  未关联可访问文章
                </p>
              )}
              <ul className="mt-3 space-y-2 text-xs text-muted-foreground">
                {current.files
                  .map((id) =>
                    state.assets.find(
                      (a) => a.id === id && store.canReadAsset(a),
                    ),
                  )
                  .filter(Boolean)
                  .map((f) => (
                    <li key={f!.id}>{f!.name}</li>
                  ))}
              </ul>
            </Panel>
            <Panel title="关联任务">
              <div className="space-y-3">
                {state.tasks
                  .filter(
                    (t) =>
                      t.conversation === current.id &&
                      (t.actor === state.actorId || store.canManage()),
                  )
                  .map((t) => (
                    <SafeLink
                      key={t.id}
                      href="/workspace/ai/tasks"
                      className="block text-xs"
                    >
                      <span className="font-medium">{t.title}</span>
                      <span className="mt-1 block text-muted-foreground">
                        {taskStates[t.status]}
                      </span>
                    </SafeLink>
                  ))}
                <SafeLink
                  href="/workspace/ai/tasks"
                  className="text-xs text-primary underline"
                >
                  进入任务管理
                </SafeLink>
              </div>
            </Panel>
          </div>
        )}
      </div>
      <Modal
        title="会话成员与上下文"
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
      >
        {editing && (
          <div className="space-y-4">
            <Field label="会话名称">
              <Input
                value={editing.name}
                onChange={(e) =>
                  setEditing({ ...editing, name: e.target.value })
                }
              />
            </Field>
            <Checks
              label="会话成员（可包含多个 Agent）"
              values={editing.members}
              onChange={(v) =>
                setEditing({
                  ...editing,
                  members: [...new Set([state.actorId, ...v])],
                })
              }
              options={state.members.filter((m) => m.status === "active")}
            />
            <Selection
              label="关联文章"
              value={editing.article}
              onChange={(v) => setEditing({ ...editing, article: v })}
              options={[
                { value: "", label: "不关联文章" },
                ...state.articles
                  .filter((a) => store.canReadArticle(a))
                  .map((a) => ({ value: a.id, label: a.title })),
              ]}
            />
            <Checks
              label="会话素材"
              values={editing.files}
              onChange={(v) => setEditing({ ...editing, files: v })}
              options={state.assets
                .filter((a) => a.status === "ready" && store.canReadAsset(a))
                .map((a) => ({ id: a.id, name: a.name }))}
            />
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <Button
              disabled={action.busy}
              onClick={async () => {
                if (await action.run(() => store.saveConversation(editing))) {
                  setSelected(editing.id);
                  setEditing(null);
                }
              }}
            >
              保存会话
            </Button>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}

export function TasksPage() {
  const { store, state } = useDemo(),
    action = useAction();
  const [filter, setFilter] = useState("all"),
    [selected, setSelected] = useState(""),
    [page, setPage] = useState(1);
  const visible = state.tasks.filter(
    (t) => t.actor === state.actorId || store.canManage(),
  );
  const tasks =
    state.scenario === "empty"
      ? []
      : visible.filter((t) => filter === "all" || t.status === filter);
  const task = visible.find((t) => t.id === selected);
  return (
    <ModulePage
      title="任务管理"
      description="把讨论变成明确分工。执行成功意味着结果已提交，文章审核与发布仍是独立操作。"
      message={action.message}
      actions={<TaskLauncher />}
    >
      <div className="flex flex-wrap gap-2">
        {[["all", "全部任务"], ...Object.entries(taskStates)].map(
          ([value, label]) => (
            <Button
              key={value}
              size="sm"
              variant={filter === value ? "default" : "outline"}
              onClick={() => {
                setFilter(value);
                setPage(1);
              }}
            >
              {label}
            </Button>
          ),
        )}
      </div>
      {!tasks.length ? (
        <ModuleEmpty title="还没有任务" />
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {tasks.slice((page - 1) * 8, page * 8).map((t) => (
            <button
              key={t.id}
              onClick={() => setSelected(t.id)}
              className="rounded-xl border bg-card p-5 text-left hover:border-primary/40"
            >
              <div className="mb-4 flex items-center justify-between gap-2">
                <ListTodo className="size-5 text-primary" />
                <Badge variant="secondary">{taskStates[t.status]}</Badge>
              </div>
              <h2 className="text-sm font-semibold">{t.title}</h2>
              <p className="mt-2 line-clamp-2 text-xs leading-6 text-muted-foreground">
                {t.instruction}
              </p>
              <p className="mt-4 border-t pt-3 text-xs text-muted-foreground">
                {state.members.find((m) => m.id === t.agent)?.name} ·{" "}
                {t.article ? `基于 v${t.base} 提交提案` : "新建草稿"}
              </p>
            </button>
          ))}
        </div>
      )}
      <ListPager total={tasks.length} page={page} onChange={setPage} />
      <Modal
        title="任务详情与执行记录"
        open={Boolean(task)}
        onClose={() => setSelected("")}
      >
        {task && (
          <div className="space-y-4">
            <div>
              <h3 className="font-semibold">{task.title}</h3>
              <p className="mt-2 whitespace-pre-wrap text-sm leading-7">
                {task.instruction}
              </p>
            </div>
            <Badge variant="secondary">
              {taskStates[task.status]}
              {task.takenOver ? " · 人工接管" : ""}
            </Badge>
            <ol className="space-y-3 rounded-lg bg-muted p-4">
              {task.logs.map((log, i) => (
                <li key={i} className="flex gap-2 text-xs leading-6">
                  <CheckCircle2 className="mt-1 size-3 shrink-0 text-primary" />
                  {log}
                </li>
              ))}
            </ol>
            <p className="text-xs text-muted-foreground">
              负责 Agent：{state.members.find((m) => m.id === task.agent)?.name}
              。每次重试创建新的执行，已成功任务不可重试。
            </p>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              {["queued", "running"].includes(task.status) && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    action.run(() => store.cancelTask(task.id), "已取消任务。")
                  }
                >
                  取消任务
                </Button>
              )}
              {["queued", "running", "failed"].includes(task.status) && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    action.run(
                      () => store.cancelTask(task.id, true),
                      "已交由人类接管，任务说明和编辑内容均保留。",
                    )
                  }
                >
                  人工接管
                </Button>
              )}
              {["failed", "cancelled"].includes(task.status) && (
                <Button
                  size="sm"
                  onClick={() =>
                    action.run(() => {
                      setSelected(store.retryTask(task.id));
                    }, "已创建新的任务执行。")
                  }
                >
                  重试任务
                </Button>
              )}
              {(task.result || (task.takenOver && task.article)) && (
                <Button asChild size="sm">
                  <SafeLink
                    href={`/workspace/articles/${task.result || task.article}`}
                  >
                    {task.result ? "查看草稿／提案" : "继续人工编辑"}
                  </SafeLink>
                </Button>
              )}
            </div>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}

export function AgentsPage() {
  const { store, state } = useDemo(),
    action = useAction();
  const [editing, setEditing] = useState<Agent | null>(null),
    [name, setName] = useState(""),
    [query, setQuery] = useState("");
  const agents =
    state.scenario === "empty"
      ? []
      : state.agents.filter((a) =>
          state.members
            .find((m) => m.id === a.id && m.status !== "removed")
            ?.name.includes(query),
        );
  return (
    <ModulePage
      title="Agent 管理"
      description="为组织增加有明确职责的协作者。提示词描述工作方式，工具和资源授权限定实际能力。"
      message={action.message}
      actions={
        <Button
          size="sm"
          disabled={!store.canManage()}
          onClick={() => {
            setName("");
            setEditing({
              id: crypto.randomUUID(),
              duty: "",
              prompt: "",
              model: "演示连接 A / 通用模型",
              tools: ["read", "proposal"],
              articles: [],
              files: [],
            });
          }}
        >
          <Plus className="size-4" />
          创建 Agent
        </Button>
      }
    >
      <div className="max-w-sm">
        <Field label="搜索 Agent">
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="按名称搜索"
          />
        </Field>
      </div>
      {!agents.length ? (
        <ModuleEmpty title="没有匹配的 Agent" />
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {agents.map((a) => {
            const member = state.members.find((m) => m.id === a.id)!;
            return (
              <Panel key={a.id} title={member.name}>
                <div className="mb-4 flex items-start justify-between">
                  <Avatar member={member} />
                  <Badge variant="secondary">
                    {member.status === "active" ? "已启用" : "已停用"}
                  </Badge>
                </div>
                <p className="text-sm leading-7">{a.duty}</p>
                <p className="mt-3 text-xs text-muted-foreground">{a.model}</p>
                <div className="mt-4 flex flex-wrap gap-2">
                  {a.tools.map((t) => (
                    <Badge variant="secondary" key={t}>
                      {
                        {
                          read: "读取上下文",
                          draft: "创建草稿",
                          proposal: "提交提案",
                        }[t]
                      }
                    </Badge>
                  ))}
                </div>
                <p className="mt-4 flex items-center gap-2 text-xs text-muted-foreground">
                  <ShieldCheck className="size-3.5" />
                  {a.articles.length} 篇文章 · {a.files.length} 份素材 ·
                  人工审核发布
                </p>
                <div className="mt-5 flex gap-2 border-t pt-4">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      setName(member.name);
                      setEditing(structuredClone(a));
                    }}
                  >
                    查看配置
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!store.canManage() || action.busy}
                    onClick={() =>
                      action.run(() =>
                        store.updateMember({
                          ...member,
                          status:
                            member.status === "active" ? "suspended" : "active",
                        }),
                      )
                    }
                  >
                    {member.status === "active" ? "停用 Agent" : "启用 Agent"}
                  </Button>
                </div>
              </Panel>
            );
          })}
        </div>
      )}
      <Modal
        title="Agent 身份与授权配置"
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
      >
        {editing && (
          <div className="space-y-4">
            <Field label="Agent 名称">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Field label="职责描述">
              <Input
                value={editing.duty}
                onChange={(e) =>
                  setEditing({ ...editing, duty: e.target.value })
                }
              />
            </Field>
            <Field label="系统提示词">
              <Textarea
                rows={4}
                value={editing.prompt}
                onChange={(e) =>
                  setEditing({ ...editing, prompt: e.target.value })
                }
              />
            </Field>
            <Selection
              label="演示模型连接"
              value={editing.model}
              onChange={(v) => setEditing({ ...editing, model: v })}
              options={[
                {
                  value: "演示连接 A / 通用模型",
                  label: "演示连接 A / 通用模型",
                },
                {
                  value: "演示连接 B / 推理模型",
                  label: "演示连接 B / 推理模型",
                },
              ]}
            />
            <Checks
              label="可调用工具"
              values={editing.tools}
              onChange={(v) => setEditing({ ...editing, tools: v })}
              options={[
                { id: "read", name: "读取授权上下文" },
                { id: "draft", name: "创建草稿" },
                { id: "proposal", name: "提交修改提案" },
              ]}
            />
            <Checks
              label="文章访问范围"
              values={editing.articles}
              onChange={(v) => setEditing({ ...editing, articles: v })}
              options={state.articles
                .filter((a) => store.canReadArticle(a))
                .map((a) => ({ id: a.id, name: a.title }))}
            />
            <Checks
              label="文件访问范围"
              values={editing.files}
              onChange={(v) => setEditing({ ...editing, files: v })}
              options={state.assets
                .filter((a) => a.status === "ready" && store.canReadAsset(a))
                .map((a) => ({ id: a.id, name: a.name }))}
            />
            <p className="rounded-lg bg-muted p-3 text-xs leading-6">
              <Bot className="mb-2 size-4 text-primary" />
              Agent
              是组织成员，不担任所有者。模型选项为合成配置，不接受真实密钥；修改提案需要人工审核。
            </p>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <Button
              disabled={!store.canManage() || action.busy}
              onClick={async () => {
                if (await action.run(() => store.saveAgent(editing, name)))
                  setEditing(null);
              }}
            >
              保存 Agent
            </Button>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}
