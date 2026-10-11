"use client";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "next/navigation";
import { Bot, MessageSquare, Plus, Send, ShieldCheck } from "lucide-react";
import { SafeLink, useDemo } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Badge } from "../ui/badge";
import { runStates, taskStatus } from "@/lib/demo/task-policy";
import { MessageResources } from "./message-resources";
import { AssetPicker } from "./files";
import { GroupMemory } from "./group-memory";
import { TaskLauncher } from "./tasks";
import type { Agent, Conversation, ResourceReference } from "@/lib/demo/types";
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
    [messageQuery, setMessageQuery] = useState(""),
    [assetPicker, setAssetPicker] = useState(false),
    [docPicker, setDocPicker] = useState(false);
  const upload = useRef<HTMLInputElement>(null);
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
  const currentMentions = current ? (mentions[current.id] ?? []) : [];
  const groupId = current?.id,
    readyCount =
      current?.messages.filter((m) => m.status === "ready").length ?? 0;
  useEffect(() => {
    if (groupId) store.markGroupRead(groupId);
  }, [store, groupId, readyCount, state.actorId]);
  function addReference(ref: ResourceReference) {
    if (!current) return;
    setRefs((old) => ({
      ...old,
      [current.id]: [...(old[current.id] ?? []), ref].slice(0, 10),
    }));
  }
  async function uploadFiles(files: File[]) {
    if (!current || !files.length) return;
    const id = current.id;
    if (files.length + (refs[id]?.length ?? 0) > 10) {
      action.setMessage("每条消息最多 10 个引用。");
      return;
    }
    await action.run(() => {
      const before = new Set(store.getSnapshot().assets.map((a) => a.id));
      store.addFiles(files, "");
      const added = store
        .getSnapshot()
        .assets.filter((a) => !before.has(a.id))
        .map((a) => ({ kind: "file" as const, id: a.id, version: a.revision }));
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
        className={`grid min-w-0 gap-4 lg:grid-cols-[210px_minmax(0,1fr)] ${contextHidden ? "xl:grid-cols-[210px_minmax(0,1fr)]" : "xl:grid-cols-[210px_minmax(0,1fr)_250px]"}`}
      >
        <div className={showConversations ? "block" : "hidden lg:block"}>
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
          <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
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
              className="h-[420px] space-y-5 overflow-y-auto p-4 sm:p-5"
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
              className="space-y-3 border-t p-4"
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                if (e.dataTransfer.files.length) {
                  e.preventDefault();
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
              <div className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setAssetPicker(true)}
                >
                  引用文件或媒体
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setDocPicker(true)}
                >
                  引用站点文档
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => upload.current?.click()}
                >
                  上传群媒体
                </Button>
                <input
                  ref={upload}
                  type="file"
                  multiple
                  className="hidden"
                  aria-label="群媒体选择"
                  onChange={(e) => {
                    void uploadFiles(Array.from(e.target.files ?? []));
                    e.target.value = "";
                  }}
                />
              </div>
              <Field label="群消息">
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
            className={`space-y-4 lg:col-span-2 xl:col-span-1 ${showContext ? "block" : "hidden"} ${contextHidden ? "xl:hidden" : "xl:block"}`}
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
      {current && (
        <>
          <AssetPicker
            open={assetPicker}
            onClose={() => setAssetPicker(false)}
            onSelect={(a) =>
              addReference({ kind: "file", id: a.id, version: a.revision })
            }
          />
          <Modal
            title="选择文档引用"
            open={docPicker}
            onClose={() => setDocPicker(false)}
          >
            {state.documents
              .filter((d) => store.canReadDocument(d))
              .map((d) => (
                <Button
                  key={d.id}
                  variant="ghost"
                  className="block w-full text-left"
                  onClick={() => {
                    addReference({
                      kind: "document",
                      id: d.id,
                      version: d.revision,
                    });
                    setDocPicker(false);
                  }}
                >
                  {d.title} · v{d.revision}
                </Button>
              ))}
          </Modal>
        </>
      )}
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
              tools: ["read", "edit", "proposal"],
              skills: [],
              sandbox: "unavailable",
              documents: [],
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
                          edit: "直接编辑草稿",
                          execute: "命令工具",
                          proposal: "提交提案",
                        }[t]
                      }
                    </Badge>
                  ))}
                </div>
                <p className="mt-4 flex items-center gap-2 text-xs text-muted-foreground">
                  <ShieldCheck className="size-3.5" />
                  {a.documents.length} 篇文档 · {a.files.length} 份素材 ·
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
                { id: "edit", name: "直接编辑文档草稿" },
                { id: "proposal", name: "提交修改提案" },
                ...(editing.sandbox === "demo"
                  ? [{ id: "execute", name: "命令工具（演示沙箱）" }]
                  : []),
              ]}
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
            <Selection
              label="命令沙箱"
              value={editing.sandbox}
              onChange={(v) =>
                setEditing({
                  ...editing,
                  sandbox: v as Agent["sandbox"],
                  tools:
                    v === "unavailable"
                      ? editing.tools.filter((t) => t !== "execute")
                      : editing.tools,
                })
              }
              options={[
                { value: "unavailable", label: "未配置（仅受控业务工具）" },
                { value: "demo", label: "演示沙箱（不执行真实命令）" },
              ]}
            />
            <label className="flex items-center gap-2 text-xs">
              <input
                type="checkbox"
                checked={editing.retainWorkspace ?? false}
                onChange={(e) =>
                  setEditing({ ...editing, retainWorkspace: e.target.checked })
                }
              />
              默认保留工作目录（浏览器内存演示）
            </label>
            <Checks
              label="文档访问范围"
              values={editing.documents}
              onChange={(v) => setEditing({ ...editing, documents: v })}
              options={state.documents
                .filter((a) => store.canReadDocument(a))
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
