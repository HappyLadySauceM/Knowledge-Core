"use client";
import { useEffect, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "next/navigation";
import { Bot, MessageSquare, Plus, Send, ShieldCheck } from "lucide-react";
import { SafeLink } from "../providers";
import { useDemo } from "../prototype-context";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Badge } from "../ui/badge";
import { runStates, taskStatus } from "@/lib/demo/task-policy";
import { MessageResources } from "./message-resources";
import { GroupMemory } from "./group-memory";
import { TaskLauncher } from "./tasks";
import type {
  Agent,
  AIConnection,
  Conversation,
  ResourceReference,
} from "@/lib/demo/types";
import {
  Avatar,
  Checks,
  Field,
  Modal,
  ModuleEmpty,
  ModulePage,
  Panel,
  Selection,
  useAction,
} from "./common";

export function AIPage() {
  const { state, store } = useDemo(),
    action = useAction();
  const params = useSearchParams();
  const [selected, setSelected] = useState(""),
    [query, setQuery] = useState(""),
    [drafts, setDrafts] = useState<Record<string, string>>({}),
    [mentions, setMentions] = useState<Record<string, string[]>>({}),
    [editing, setEditing] = useState<Omit<Conversation, "messages"> | null>(
      null,
    );
  const [refs, setRefs] = useState<Record<string, ResourceReference[]>>({}),
    [reply, setReply] = useState<Record<string, string>>({}),
    [messageQuery, setMessageQuery] = useState("");
  const [showConversations, setShowConversations] = useState(false),
    [showContext, setShowContext] = useState(false);
  const [contextHidden, setContextHidden] = useState(false);
  const wide = useSyncExternalStore(
    (callback) => {
      const media = window.matchMedia("(min-width:1280px)");
      media.addEventListener("change", callback);
      return () => media.removeEventListener("change", callback);
    },
    () => window.matchMedia("(min-width:1280px)").matches,
    () => false,
  );
  const conversations =
    state.scenario === "empty"
      ? []
      : state.conversations.filter(
          (c) => c.members.includes(state.actorId) && c.name.includes(query),
        );
  const current =
    conversations.find(
      (c) =>
        c.id === (selected || params.get("group") || "conversation-editorial"),
    ) ?? conversations[0];
  const contextDocument = state.documents.find(
    (a) => a.id === current?.document && store.canReadDocument(a),
  );
  const detected = store.messageLinks(
    current ? (drafts[current.id] ?? "") : "",
    typeof window === "undefined"
      ? "http://localhost:3000"
      : window.location.origin,
  );
  const currentMentions = current ? (mentions[current.id] ?? []) : [];
  const groupId = current?.id,
    readyCount =
      current?.messages.filter((m) => m.status === "ready").length ?? 0;
  useEffect(() => {
    if (groupId) store.markGroupRead(groupId);
  }, [store, groupId, readyCount, state.actorId]);
  async function uploadFiles(files: File[]) {
    if (!current || !files.length) return;
    const id = current.id;
    if (files.length + (refs[id]?.length ?? 0) > 10) {
      action.setMessage("每条消息最多 10 个引用。");
      return;
    }
    await action.run(() => {
      const added = store.addGroupFiles(id, files);
      setRefs((old) => ({ ...old, [id]: [...(old[id] ?? []), ...added] }));
    }, "媒体保存在浏览器内存，就绪后可发送。");
  }
  function editConversation(c: Conversation) {
    setEditing({
      id: c.id,
      name: c.name,
      members: [...c.members],
      document: c.document,
      files: [...c.files],
      avatar: c.avatar ?? "💬",
      announcement: c.announcement ?? "",
      owner: c.owner,
    });
  }
  async function send() {
    if (!current) return;
    const id = current.id,
      captured = drafts[id] ?? "";
    if (
      await action.run(
        () =>
          store.sendMessage(
            id,
            captured,
            mentions[id] ?? [],
            refs[id] ?? [],
            reply[id],
            window.location.origin,
          ),
        "消息已发送；仅被提及的 Agent 生成模拟回复。",
      )
    ) {
      setDrafts((old) => ({
        ...old,
        [id]: old[id] === captured ? "" : old[id],
      }));
      setMentions((old) => ({ ...old, [id]: [] }));
      setRefs((old) => ({ ...old, [id]: old[id] === refs[id] ? [] : old[id] }));
      setReply((old) => ({
        ...old,
        [id]: old[id] === reply[id] ? "" : old[id],
      }));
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
      viewport
      title="组织群聊"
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
            群列表
          </Button>
          <Button
            size="sm"
            variant="outline"
            aria-expanded={wide ? !contextHidden : showContext}
            onClick={() => {
              if (wide) setContextHidden(!contextHidden);
              else setShowContext(!showContext);
            }}
          >
            群资料
          </Button>
          <Button
            size="sm"
            onClick={() =>
              setEditing({
                id: crypto.randomUUID(),
                name: "",
                members: [state.actorId],
                document: "",
                files: [],
              })
            }
          >
            <Plus className="size-4" />
            新建群
          </Button>
        </>
      }
    >
      <div
        className={`grid min-w-0 min-h-0 flex-1 items-stretch gap-4 overflow-hidden lg:grid-cols-[210px_minmax(0,1fr)] ${contextHidden ? "xl:grid-cols-[210px_minmax(0,1fr)]" : "xl:grid-cols-[210px_minmax(0,1fr)_250px]"}`}
      >
        <div
          className={`${showConversations ? "block" : "hidden lg:block"} min-h-0 overflow-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden [&>section]:min-h-full`}
        >
          <Panel title="组织群聊">
            <Field label="搜索群聊">
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="群聊名称"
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
                  <span className="mb-2 block text-lg">{c.avatar ?? "💬"}</span>
                  <MessageSquare className="sr-only" />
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
          <ModuleEmpty title="还没有协作群聊" />
        ) : (
          <section
            className="min-h-0 min-w-0 flex flex-col overflow-hidden rounded-xl border bg-card"
            onDragOver={(e) => {
              if (e.dataTransfer.types.includes("Files")) e.preventDefault();
            }}
            onDrop={(e) => {
              if (e.dataTransfer.files.length) {
                e.preventDefault();
                e.stopPropagation();
                void uploadFiles(Array.from(e.dataTransfer.files));
              }
            }}
          >
            <header className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
              <div>
                <h2 className="text-sm font-semibold">
                  {current.avatar ?? "💬"} {current.name}
                </h2>
                <p className="mt-1 text-[10px] text-muted-foreground">
                  多人、多 Agent · 合成数据
                </p>
              </div>
              <Button
                size="sm"
                variant="ghost"
                disabled={!store.canManageGroup(current)}
                onClick={() => {
                  editConversation(current);
                }}
              >
                成员与上下文
              </Button>
            </header>
            {current.announcement && (
              <p className="border-b bg-accent/30 px-4 py-2 text-xs leading-6">
                群公告：{current.announcement}
              </p>
            )}
            <div className="px-4 py-2 border-b">
              <Field label="搜索群消息">
                <Input
                  value={messageQuery}
                  onChange={(e) => setMessageQuery(e.target.value)}
                  placeholder="搜索当前群的讨论"
                />
              </Field>
            </div>
            <div
              role="log"
              aria-label="群聊消息"
              aria-live="polite"
              tabIndex={0}
              className="min-h-0 flex-1 space-y-5 overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden p-4 sm:p-5"
            >
              {current.messages
                .filter((m) => m.body.includes(messageQuery))
                .map((message) => {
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
                        {message.replyTo && (
                          <p className="mb-1 rounded border px-2 py-1 text-xs text-muted-foreground">
                            回复：
                            {current.messages
                              .find((m) => m.id === message.replyTo)
                              ?.body.slice(0, 120) ?? "历史消息"}
                          </p>
                        )}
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
                        <p className="whitespace-pre-wrap rounded-lg bg-muted/60 px-3 py-3 text-sm leading-7 break-words [overflow-wrap:anywhere]">
                          {message.body}
                        </p>
                        <MessageResources
                          links={message.links}
                          references={message.references}
                          citations={message.citations}
                        />
                        {message.status === "ready" && (
                          <div className="mt-2 flex flex-wrap gap-2">
                            <Button
                              size="xs"
                              variant="ghost"
                              onClick={() =>
                                setReply((old) => ({
                                  ...old,
                                  [current.id]: message.id,
                                }))
                              }
                            >
                              回复消息
                            </Button>
                            <TaskLauncher
                              documentId={current.document}
                              conversationId={current.id}
                              sourceMessage={message.id}
                              initialInstruction={message.body}
                              label="转为任务"
                            />
                          </div>
                        )}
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
            <div
              className="max-h-[55%] shrink-0 space-y-3 overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden border-t p-4"
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                if (e.dataTransfer.files.length) {
                  e.preventDefault();
                  e.stopPropagation();
                  void uploadFiles(Array.from(e.dataTransfer.files));
                }
              }}
            >
              {reply[current.id] && (
                <p className="rounded-lg bg-muted p-2 text-xs">
                  正在回复：
                  {current.messages
                    .find((m) => m.id === reply[current.id])
                    ?.body.slice(0, 100)}
                  <Button
                    size="xs"
                    variant="ghost"
                    onClick={() =>
                      setReply((old) => ({ ...old, [current.id]: "" }))
                    }
                  >
                    取消回复
                  </Button>
                </p>
              )}
              {(refs[current.id] ?? []).length > 0 && (
                <div className="space-y-2">
                  <p className="text-xs">待发送引用（上传就绪后才能发送）</p>
                  <MessageResources references={refs[current.id]} />
                  {refs[current.id].map((r, i) => (
                    <Button
                      key={i}
                      size="xs"
                      variant="ghost"
                      onClick={() =>
                        setRefs((old) => ({
                          ...old,
                          [current.id]: old[current.id].filter(
                            (_, index) => index !== i,
                          ),
                        }))
                      }
                    >
                      移除引用 {i + 1}
                    </Button>
                  ))}
                </div>
              )}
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
              <p className="text-xs text-muted-foreground">
                粘贴站点文档或文件链接自动生成引用；拖入媒体加入附件库，保留群来源访问范围。
              </p>
              <Field label="群消息">
                <Textarea
                  rows={3}
                  value={drafts[current.id] ?? ""}
                  onChange={(e) =>
                    setDrafts({ ...drafts, [current.id]: e.target.value })
                  }
                  placeholder="写下消息或粘贴链接；媒体可直接拖入…"
                  onPaste={(e) => {
                    const files = Array.from(e.clipboardData.files);
                    if (files.length) {
                      e.preventDefault();
                      void uploadFiles(files);
                    }
                  }}
                />
              </Field>
              {(detected.references.length > 0 ||
                detected.links.length > 0) && (
                <div aria-label="链接识别预览">
                  <MessageResources
                    references={detected.references}
                    links={detected.links}
                  />
                </div>
              )}
              <div className="flex flex-wrap items-center justify-between gap-2">
                <TaskLauncher conversationId={current.id} />
                <Button
                  size="sm"
                  disabled={
                    action.busy ||
                    (!drafts[current.id]?.trim() &&
                      !refs[current.id]?.length) ||
                    (refs[current.id] ?? []).some(
                      (r) => !store.canReadReference(r),
                    )
                  }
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
            className={`space-y-4 min-h-0 overflow-y-auto lg:col-span-2 xl:col-span-1 ${showContext ? "block" : "hidden"} ${contextHidden ? "xl:hidden" : "xl:block"}`}
          >
            <GroupMemory key={current.id} groupId={current.id} />
            <Panel title="群聊成员">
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
            <Panel title="文档与素材">
              {contextDocument ? (
                <SafeLink
                  href={`/workspace/documents/${contextDocument.id}`}
                  className="text-xs font-medium text-primary underline"
                >
                  {contextDocument.title} · v{contextDocument.revision}
                </SafeLink>
              ) : (
                <p className="text-xs text-muted-foreground">
                  未关联可访问文档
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
                        {runStates[taskStatus(state, t)]}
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
        title="群聊成员与上下文"
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
      >
        {editing && (
          <div className="space-y-4">
            <Field label="群头像（Emoji）">
              <Input
                maxLength={8}
                value={editing.avatar ?? "💬"}
                onChange={(e) =>
                  setEditing({ ...editing, avatar: e.target.value })
                }
              />
            </Field>
            <Field label="群公告">
              <Textarea
                maxLength={2000}
                value={editing.announcement ?? ""}
                onChange={(e) =>
                  setEditing({ ...editing, announcement: e.target.value })
                }
              />
            </Field>
            <Field label="群聊名称">
              <Input
                value={editing.name}
                onChange={(e) =>
                  setEditing({ ...editing, name: e.target.value })
                }
              />
            </Field>
            <Checks
              label="群聊成员（可包含多个 Agent）"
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
              label="关联文档"
              value={editing.document}
              onChange={(v) => setEditing({ ...editing, document: v })}
              options={[
                { value: "", label: "不关联文档" },
                ...state.documents
                  .filter((a) => store.canReadDocument(a))
                  .map((a) => ({ value: a.id, label: a.title })),
              ]}
            />
            <Checks
              label="群聊素材"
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
              保存群聊
            </Button>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}

export function AgentsPage() {
  const { store, state } = useDemo(),
    action = useAction();
  const [tab, setTab] = useState("agents");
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
      description="为组织增加有明确职责的协作者。任务自动使用发起者可见资料，只修改指定目标。"
      message={action.message}
      actions={
        tab === "agents" && (
          <Button
            size="sm"
            disabled={!store.canManage() || !state.aiConnections.length}
            onClick={() => {
              setName("");
              setEditing({
                id: crypto.randomUUID(),
                duty: "",
                prompt: "",
                connection: state.aiConnections[0]?.id ?? "",
                model: state.aiConnections[0]?.models[0] ?? "",
                skills: [],
              });
            }}
          >
            <Plus className="size-4" />
            创建 Agent
          </Button>
        )
      }
    >
      <div
        role="tablist"
        aria-label="AI 管理模块"
        className="flex gap-2 border-b pb-3"
      >
        <Button
          role="tab"
          aria-selected={tab === "agents"}
          variant={tab === "agents" ? "default" : "ghost"}
          onClick={() => setTab("agents")}
        >
          Agent 管理
        </Button>
        <Button
          role="tab"
          aria-selected={tab === "keys"}
          variant={tab === "keys" ? "default" : "ghost"}
          onClick={() => setTab("keys")}
        >
          AI API Key 管理
        </Button>
      </div>
      {tab === "keys" ? (
        <AIConnections />
      ) : (
        <>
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
                    <p className="mt-3 text-xs text-muted-foreground">
                      {
                        state.aiConnections.find((c) => c.id === a.connection)
                          ?.name
                      }{" "}
                      / {a.model}
                    </p>
                    <p className="mt-4 flex items-center gap-2 text-xs text-muted-foreground">
                      <ShieldCheck className="size-3.5" />
                      自动检索可见资料 · 只修改任务目标 · {a.skills.length} 个
                      Skill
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
                                member.status === "active"
                                  ? "suspended"
                                  : "active",
                            }),
                          )
                        }
                      >
                        {member.status === "active"
                          ? "停用 Agent"
                          : "启用 Agent"}
                      </Button>
                    </div>
                  </Panel>
                );
              })}
            </div>
          )}
        </>
      )}
      <Modal
        title="Agent 配置"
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
              label="AI API 连接"
              value={editing.connection}
              onChange={(v) =>
                setEditing({
                  ...editing,
                  connection: v,
                  model:
                    state.aiConnections.find((c) => c.id === v)?.models[0] ??
                    "",
                })
              }
              options={state.aiConnections.map((c) => ({
                value: c.id,
                label: `${c.name} · ${c.provider}`,
              }))}
            />
            <Selection
              label="模型"
              value={editing.model}
              onChange={(v) => setEditing({ ...editing, model: v })}
              options={(
                state.aiConnections.find((c) => c.id === editing.connection)
                  ?.models ?? []
              ).map((m) => ({ value: m, label: m }))}
            />
            <Checks
              label="内置 Skill"
              values={editing.skills}
              onChange={(v) => setEditing({ ...editing, skills: v })}
              options={state.skills.filter((s) => store.canUseSkill(s.id))}
            />
            <details className="rounded-lg border p-3 text-xs leading-6">
              <summary className="font-medium">查看 Skill 操作指南</summary>
              {state.skills
                .filter((s) => store.canUseSkill(s.id))
                .map((s) => (
                  <p className="mt-3" key={s.id}>
                    <strong>{s.name}：</strong>
                    {s.instruction}
                  </p>
                ))}
              <p className="mt-3 text-muted-foreground">
                Skill 只提供工作流程，不扩大工具或资源授权。
              </p>
            </details>
            <p className="rounded-lg bg-muted p-3 text-xs leading-6">
              <Bot className="mb-2 size-4 text-primary" />
              Agent 按任务目标工作，无需逐项配置权限。连接由 AI API Key
              管理维护，当前只演示配置，不调用模型；发布须在任务中明确选择。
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

function AIConnections() {
  const { store, state } = useDemo(),
    action = useAction();
  const [editing, setEditing] = useState<AIConnection | null>(null);
  const [key, setKey] = useState(""),
    [models, setModels] = useState("");
  const providers = [
    "OpenAI",
    "Anthropic",
    "Google Gemini",
    "DeepSeek",
    "通义千问",
    "智谱 AI",
    "火山引擎",
    "自定义",
  ];
  function open(connection: AIConnection) {
    setEditing(structuredClone(connection));
    setKey("");
    setModels(connection.models.join("\n"));
    action.setMessage("");
  }
  return (
    <section aria-label="AI API Key 管理" className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">AI API Key 管理</h2>
          <p className="mt-2 text-sm text-muted-foreground">
            统一管理厂商连接，多个 Agent 可共用。支持常用厂商和自定义 API 地址。
          </p>
        </div>
        <Button
          size="sm"
          disabled={!store.canManage()}
          onClick={() =>
            open({
              id: crypto.randomUUID(),
              name: "",
              provider: "OpenAI",
              protocol: "openai",
              baseUrl: "",
              models: [],
              keyConfigured: false,
            })
          }
        >
          <Plus className="size-4" />
          添加 API 连接
        </Button>
      </div>
      <p className="rounded-lg bg-muted p-3 text-xs leading-6">
        浏览器内存演示：只接受 demo-
        开头的占位密钥，不保存原文、不验证连接、不发送网络请求；刷新后重置。
      </p>
      {action.message && (
        <p role="status" className="text-sm">
          {action.message}
        </p>
      )}
      <div className="grid gap-4 lg:grid-cols-2">
        {(state.scenario === "empty" ? [] : state.aiConnections).map((c) => (
          <Panel key={c.id} title={c.name}>
            <div className="flex justify-between gap-3">
              <span className="text-sm">{c.provider}</span>
              <Badge variant="secondary">已配置演示密钥</Badge>
            </div>
            <p className="mt-3 break-all text-xs text-muted-foreground">
              {c.baseUrl}
            </p>
            <p className="mt-3 text-xs">模型：{c.models.join("、")}</p>
            <p className="mt-2 text-xs text-muted-foreground">
              {state.agents.filter((a) => a.connection === c.id).length} 个
              Agent 使用此连接
            </p>
            <div className="mt-4 flex gap-2 border-t pt-4">
              <Button
                variant="outline"
                size="sm"
                disabled={!store.canManage()}
                onClick={() => open(c)}
              >
                编辑连接
              </Button>
              <Button
                variant="ghost"
                size="sm"
                disabled={!store.canManage() || action.busy}
                onClick={() =>
                  action.run(
                    () => store.deleteAIConnection(c.id),
                    "连接已删除。",
                  )
                }
              >
                删除连接
              </Button>
            </div>
          </Panel>
        ))}
      </div>
      {(!state.aiConnections.length || state.scenario === "empty") && (
        <ModuleEmpty title="尚未配置 API 连接" />
      )}
      <Modal
        title="AI API 连接配置"
        open={Boolean(editing)}
        onClose={() => {
          setEditing(null);
          setKey("");
        }}
      >
        {editing && (
          <div className="space-y-4">
            <Field label="连接名称">
              <Input
                value={editing.name}
                onChange={(e) =>
                  setEditing({ ...editing, name: e.target.value })
                }
              />
            </Field>
            <Selection
              label="AI 厂商"
              value={editing.provider}
              options={providers.map((p) => ({ value: p, label: p }))}
              onChange={(v) =>
                setEditing({
                  ...editing,
                  provider: v,
                  protocol:
                    v === "Anthropic"
                      ? "anthropic"
                      : v === "Google Gemini"
                        ? "gemini"
                        : "openai",
                })
              }
            />
            <Selection
              label="接口格式"
              value={editing.protocol}
              options={[
                { value: "openai", label: "OpenAI 兼容格式" },
                { value: "anthropic", label: "Anthropic Messages 格式" },
                { value: "gemini", label: "Gemini 格式" },
              ]}
              onChange={(v) =>
                setEditing({
                  ...editing,
                  protocol: v as AIConnection["protocol"],
                })
              }
            />
            <Field label="API Base URL">
              <Input
                value={editing.baseUrl}
                placeholder="填写厂商或自定义 API 的基础地址"
                onChange={(e) =>
                  setEditing({ ...editing, baseUrl: e.target.value })
                }
              />
            </Field>
            <Field label="演示 API Key">
              <Input
                type="password"
                autoComplete="off"
                value={key}
                placeholder={
                  editing.keyConfigured
                    ? "已配置；留空保留，输入 demo- 开头的值替换"
                    : "例如 demo-example"
                }
                onChange={(e) => setKey(e.target.value)}
              />
            </Field>
            <Field label="可用模型（每行一个模型 ID）">
              <Textarea
                rows={3}
                value={models}
                onChange={(e) => setModels(e.target.value)}
              />
            </Field>
            <p className="text-xs leading-6 text-muted-foreground">
              模型由管理员填写；当前不会从厂商拉取或校验。接口格式与地址须按服务商文档配置。
            </p>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <Button
              disabled={!store.canManage() || action.busy}
              onClick={async () => {
                if (
                  await action.run(
                    () =>
                      store.saveAIConnection(
                        { ...editing, models: models.split("\n") },
                        key,
                      ),
                    "演示连接已保存。",
                  )
                ) {
                  setEditing(null);
                  setKey("");
                }
              }}
            >
              保存连接
            </Button>
          </div>
        )}
      </Modal>
    </section>
  );
}
