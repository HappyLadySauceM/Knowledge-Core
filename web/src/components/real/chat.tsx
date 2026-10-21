"use client";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Info, MessageSquare, Send } from "lucide-react";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../ui/sheet";
import { Button } from "../ui/button";
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type {
  Member,
  Page,
  Article,
  AgentConfiguration,
} from "@/lib/api/types";
import { SafeLink, useGuard } from "../providers";
import { Markdown } from "../markdown";
import { AssetPicker } from "./files";
import { ReplyStatus } from "./reply-status";
import { GroupResources } from "./group-resources";

type Participant = { id: string; kind: "human" | "agent" };
type Group = {
  id: string;
  organization_id: string;
  owner_id: string;
  name: string;
  avatar: string;
  announcement: string;
  participants: Participant[];
  version: number;
  last_sequence: number;
  read_sequence: number;
  references: Reference[];
};
type Reference = { kind: "document" | "file"; id: string; revision: number };
type ChatMessage = {
  id: string;
  group_id: string;
  author_id: string;
  author_kind: string;
  body: string;
  reply_to_id: string;
  sequence: number;
  created_at: number;
  references: Reference[];
  mentions: Participant[];
  reply_run_ids?: string[];
};
const panel = "space-y-3 rounded-lg border bg-card p-4",
  button = "rounded-md border px-3 py-2 text-sm disabled:opacity-40",
  input = "w-full rounded-md border bg-background p-2";
export function Chat() {
  const { organization, user } = useOrganization(),
    [search, setSearch] = useState(""),
    [offset, setOffset] = useState(0),
    [selected, setSelected] = useState(""),
    [listOpen, setListOpen] = useState(false),
    [editing, setEditing] = useState<Group | null | undefined>(),
    guard = useGuard();
  const prefix = organization ? organizationPath(organization.id) : "";
  const groups = useQuery({
    queryKey: ["groups", organization?.id, search, offset],
    enabled: !!prefix,
    queryFn: ({ signal }) =>
      api<Group[]>(
        `${prefix}/groups?q=${encodeURIComponent(search)}&offset=${offset}&limit=50`,
        { signal },
      ),
    refetchInterval: 3000,
  });
  const people = useInfiniteQuery({
    queryKey: ["chat-members", organization?.id],
    enabled: !!prefix,
    initialPageParam: 0,
    queryFn: ({ signal, pageParam }) =>
      api<Page<Member>>(`${prefix}/members?offset=${pageParam}&limit=100`, {
        signal,
      }),
    getNextPageParam: (last, pages) =>
      last.items.length === 100 ? pages.length * 100 : undefined,
  });
  const agents = useInfiniteQuery({
    queryKey: ["chat-agents", organization?.id],
    enabled: !!prefix,
    initialPageParam: 0,
    queryFn: ({ signal, pageParam }) =>
      api<AgentConfiguration[]>(
        `${prefix}/agents?offset=${pageParam}&limit=100`,
        { signal },
      ),
    getNextPageParam: (last, pages) =>
      last.length === 100 ? pages.length * 100 : undefined,
  });
  if (!organization || !user.data) return <p>请先登录并加入组织。</p>;
  const members = people.data?.pages.flatMap((p) => p.items) ?? [],
    robots = agents.data?.pages.flat() ?? [];
  const groupList = (
    <div className="flex min-h-0 flex-1 flex-col gap-4 p-4">
      <label>
        查找群聊
        <input
          className={input}
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            setOffset(0);
          }}
        />
      </label>
      <button
        className={button}
        onClick={() => {
          if (guard.canLeave()) {
            setEditing(null);
            setListOpen(false);
          }
        }}
      >
        新建群聊
      </button>
      <div
        className="min-h-0 flex-1 space-y-2 overflow-y-auto"
        aria-label="可读群聊"
      >
        {groups.isPending && <p role="status">正在查找群聊…</p>}
        {groups.error && <p role="alert">{message(groups.error)}</p>}
        {!groups.error && groups.data?.length === 0 && (
          <p className="py-8 text-center text-sm text-muted-foreground">
            没有可读群聊。
          </p>
        )}
        {!groups.error &&
          groups.data?.map((g) => (
            <button
              className={`${button} block w-full break-words text-left leading-relaxed ${selected === g.id ? "border-foreground/20 bg-accent font-medium text-accent-foreground" : "border-transparent bg-card hover:bg-muted"}`}
              key={g.id}
              aria-pressed={selected === g.id}
              onClick={() => {
                if (guard.canLeave()) {
                  setSelected(g.id);
                  setListOpen(false);
                  setEditing(undefined);
                }
              }}
            >
              {g.avatar} {g.name}
              {g.last_sequence > g.read_sequence ? " · 有未读" : ""}
            </button>
          ))}
      </div>
      <div className="flex shrink-0 gap-2 border-t pt-4">
        <button
          className={button}
          disabled={!offset}
          onClick={() => setOffset(Math.max(0, offset - 50))}
        >
          上一页群聊
        </button>
        <button
          className={button}
          disabled={groups.data?.length !== 50}
          onClick={() => setOffset(offset + 50)}
        >
          下一页群聊
        </button>
      </div>
    </div>
  );
  return (
    <section className="flex min-h-0 flex-1 flex-col gap-5">
      <header className="flex shrink-0 items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">群聊</h1>
          <p className="mt-2 hidden text-sm text-muted-foreground sm:block">
            与成员和 Agent 讨论，业务操作仍需明确委托。
          </p>
        </div>
        <Button
          variant="outline"
          className="lg:hidden"
          onClick={() => setListOpen(true)}
        >
          <MessageSquare aria-hidden="true" />
          群聊列表
        </Button>
      </header>
      <Sheet open={listOpen} onOpenChange={setListOpen}>
        <SheetContent side="left" className="w-[min(90vw,360px)] gap-0">
          <SheetHeader className="p-5">
            <SheetTitle>群聊列表</SheetTitle>
            <SheetDescription>仅显示当前有权读取的群聊。</SheetDescription>
          </SheetHeader>
          {groupList}
        </SheetContent>
      </Sheet>
      <div className="grid min-h-0 flex-1 grid-rows-[minmax(0,1fr)] gap-4 lg:grid-cols-[14rem_minmax(0,1fr)]">
        <aside className="hidden min-h-0 flex-col overflow-hidden rounded-lg border bg-card lg:flex">
          {groupList}
        </aside>
        <section className="flex min-h-0 min-w-0 flex-col overflow-hidden">
          {editing !== undefined ? (
            <div className="min-h-0 overflow-y-auto rounded-lg border bg-card p-5">
              <GroupEditor
                key={editing?.id ?? "new"}
                group={editing}
                prefix={prefix}
                actor={user.data.id}
                people={members}
                agents={robots}
                loadPeople={() => people.fetchNextPage()}
                morePeople={people.hasNextPage}
                loadAgents={() => agents.fetchNextPage()}
                moreAgents={agents.hasNextPage}
                done={(id) => {
                  setEditing(undefined);
                  if (id) setSelected(id);
                }}
              />
            </div>
          ) : selected ? (
            <Conversation
              key={selected}
              id={selected}
              prefix={prefix}
              actor={user.data.id}
              members={members}
              robots={robots}
              manage={
                organization.role === "owner" || organization.role === "admin"
              }
              edit={setEditing}
            />
          ) : (
            <div className="flex min-h-64 flex-1 flex-col items-center justify-center rounded-lg border border-dashed bg-card p-8 text-center">
              <MessageSquare
                className="mb-4 size-8 text-muted-foreground"
                aria-hidden="true"
              />
              <p className="font-medium">选择群聊，或新建真实群聊。</p>
              <p className="mt-3 text-sm text-muted-foreground">
                消息会持久保存；明确提及 Agent 才会发起回复。
              </p>
              <Button
                variant="outline"
                className="mt-5 lg:hidden"
                onClick={() => setListOpen(true)}
              >
                打开群聊列表
              </Button>
            </div>
          )}
        </section>
      </div>
    </section>
  );
}
function GroupEditor({
  group,
  prefix,
  actor,
  people,
  agents,
  loadPeople,
  morePeople,
  loadAgents,
  moreAgents,
  done,
}: {
  group: Group | null;
  prefix: string;
  actor: string;
  people: Member[];
  agents: AgentConfiguration[];
  loadPeople: () => unknown;
  morePeople: boolean;
  loadAgents: () => unknown;
  moreAgents: boolean;
  done: (id?: string) => void;
}) {
  const qc = useQueryClient(),
    guard = useGuard(),
    [name, setName] = useState(group?.name ?? ""),
    [avatar, setAvatar] = useState(group?.avatar ?? ""),
    [announcement, setAnnouncement] = useState(group?.announcement ?? ""),
    [participants, setParticipants] = useState<Participant[]>(
      group?.participants ?? [{ id: actor, kind: "human" }],
    ),
    [error, setError] = useState(""),
    [pending, setPending] = useState(false),
    [dirty, setDirty] = useState(false);
  useEffect(() => {
    guard.setDirty(dirty || pending);
    return () => guard.setDirty(false);
  }, [guard, dirty, pending]);
  const owner = group?.owner_id ?? actor,
    canMembers = owner === actor;
  function toggle(id: string, kind: Participant["kind"]) {
    setDirty(true);
    setParticipants((p) =>
      p.some((v) => v.id === id)
        ? p.filter((v) => v.id !== id)
        : [...p, { id, kind }],
    );
  }
  return (
    <form
      className={panel}
      onSubmit={async (e) => {
        e.preventDefault();
        setError("");
        setPending(true);
        try {
          const v = await api<Group>(
            prefix + "/groups" + (group ? "/" + group.id : ""),
            {
              method: group ? "PATCH" : "POST",
              body: {
                name,
                avatar,
                announcement,
                participants,
                expected_version: group?.version ?? 0,
              },
            },
          );
          setDirty(false);
          await qc.invalidateQueries({ queryKey: ["groups"] });
          await qc.invalidateQueries({ queryKey: ["group", group?.id] });
          done(v.id);
        } catch (e) {
          setError(message(e));
        } finally {
          setPending(false);
        }
      }}
    >
      <h2 className="text-lg font-semibold">{group ? "群设置" : "新建群聊"}</h2>
      <label className="block">
        群名称
        <input
          className={input}
          required
          maxLength={100}
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            setDirty(true);
          }}
        />
      </label>
      <label className="block">
        群头像字符
        <input
          className={input}
          maxLength={16}
          value={avatar}
          onChange={(e) => {
            setAvatar(e.target.value);
            setDirty(true);
          }}
        />
      </label>
      <label className="block">
        群公告
        <textarea
          className={input}
          maxLength={2000}
          value={announcement}
          onChange={(e) => {
            setAnnouncement(e.target.value);
            setDirty(true);
          }}
        />
      </label>
      <fieldset disabled={!canMembers || pending}>
        <legend>阅览成员（仅群主修改，最多 100 位参与者）</legend>
        {people
          .filter((p) => p.status === "active")
          .map((p) => (
            <label key={p.user_id} className="block">
              <input
                type="checkbox"
                checked={participants.some((v) => v.id === p.user_id)}
                disabled={p.user_id === owner}
                onChange={() => toggle(p.user_id, "human")}
              />
              {p.display_name} · {p.email}
            </label>
          ))}
        {morePeople && (
          <button type="button" className={button} onClick={loadPeople}>
            加载更多人类成员
          </button>
        )}
        {agents.map((a) => (
          <label key={a.id} className="block">
            <input
              type="checkbox"
              checked={participants.some((p) => p.id === a.id)}
              disabled={!a.enabled && !participants.some((p) => p.id === a.id)}
              onChange={() => toggle(a.id, "agent")}
            />
            {a.name} · 独立 Agent{a.enabled ? "" : " · 已停用"}
          </label>
        ))}
        {moreAgents && (
          <button type="button" className={button} onClick={loadAgents}>
            加载更多 Agent
          </button>
        )}
      </fieldset>
      {error && (
        <p role="alert">{error} 本地输入仍保留，请关闭设置后重新载入核对。</p>
      )}
      <button
        className={button}
        disabled={pending || participants.length > 100}
      >
        保存群设置
      </button>
      <button
        className={button}
        type="button"
        disabled={pending}
        onClick={() => {
          if (guard.canLeave()) done();
        }}
      >
        关闭群设置
      </button>
    </form>
  );
}
function Conversation({
  id,
  prefix,
  actor,
  members,
  robots,
  manage,
  edit,
}: {
  id: string;
  prefix: string;
  actor: string;
  members: Member[];
  robots: AgentConfiguration[];
  manage: boolean;
  edit: (g: Group) => void;
}) {
  const qc = useQueryClient(),
    guard = useGuard(),
    [before, setBefore] = useState(0),
    [retained, setRetained] = useState<ChatMessage[]>([]),
    [atBottom, setAtBottom] = useState(true),
    [detailsOpen, setDetailsOpen] = useState(false),
    [pinsOpen, setPinsOpen] = useState(false),
    [body, setBody] = useState(""),
    [reply, setReply] = useState(""),
    [refs, setRefs] = useState<Reference[]>([]),
    [mentions, setMentions] = useState<string[]>([]),
    [agentMentions, setAgentMentions] = useState<string[]>([]),
    [picker, setPicker] = useState(false),
    [docs, setDocs] = useState(false),
    [docOffset, setDocOffset] = useState(0),
    [pending, setPending] = useState(false),
    [error, setError] = useState("");
  const scroll = useRef<HTMLDivElement>(null),
    messageContent = useRef<HTMLDivElement>(null),
    follow = useRef(true),
    resetLatest = useRef(false),
    anchor = useRef<{ top: number; height: number } | null>(null);
  const group = useQuery({
    queryKey: ["group", id],
    queryFn: ({ signal }) => api<Group>(`${prefix}/groups/${id}`, { signal }),
    refetchInterval: 3000,
  });
  const messages = useQuery({
    queryKey: ["messages", id, before],
    enabled: !!group.data && !group.error,
    queryFn: ({ signal }) =>
      api<ChatMessage[]>(
        `${prefix}/groups/${id}/messages?limit=50${before ? `&before=${before}` : ""}`,
        { signal },
      ),
    refetchInterval: before ? false : 2000,
    structuralSharing: (previous, next) => {
      if (before) return next;
      if (resetLatest.current) {
        resetLatest.current = false;
        return next;
      }
      if (
        !Array.isArray(previous) ||
        !Array.isArray(next) ||
        !previous.length ||
        !next.length
      )
        return next;
      const older = previous as ChatMessage[],
        newer = next as ChatMessage[];
      if (newer[0].sequence > older[older.length - 1].sequence + 1)
        return follow.current ? next : previous;
      const combined = Array.from(
        new Map([...older, ...newer].map((item) => [item.id, item])).values(),
      ).sort((a, b) => a.sequence - b.sequence);
      return follow.current ? combined.slice(-200) : combined.slice(0, 200);
    },
  });
  const documents = useQuery({
    queryKey: ["chat-documents", prefix, docOffset],
    enabled: docs,
    queryFn: ({ signal }) =>
      api<Article[]>(`${prefix}/articles?offset=${docOffset}&limit=50`, {
        signal,
      }),
  });
  useEffect(() => {
    guard.setDirty(
      !!body ||
        !!reply ||
        refs.length > 0 ||
        mentions.length > 0 ||
        agentMentions.length > 0 ||
        pending,
    );
    return () => guard.setDirty(false);
  }, [guard, body, reply, mentions, agentMentions, refs, pending]);
  // Keep a bounded history window; prepend older pages without resetting the reading anchor.
  // 保留有界历史窗口；向前加载时维持阅读锚点，不回跳到最新消息。
  const visibleMessages = before
    ? Array.from(
        new Map(
          [...(messages.data ?? []), ...retained].map((item) => [
            item.id,
            item,
          ]),
        ).values(),
      ).sort((a, b) => a.sequence - b.sequence)
    : (messages.data ?? []);
  useLayoutEffect(() => {
    const pane = scroll.current;
    if (!pane) return;
    if (anchor.current && messages.data) {
      pane.scrollTop =
        anchor.current.top + pane.scrollHeight - anchor.current.height;
      anchor.current = null;
    } else if (!before && follow.current) pane.scrollTop = pane.scrollHeight;
  }, [messages.data, before]);
  useEffect(() => {
    const pane = scroll.current;
    if (!pane) return;
    const observer = new ResizeObserver(() => {
      if (!before && follow.current) pane.scrollTop = pane.scrollHeight;
    });
    observer.observe(pane);
    if (messageContent.current) observer.observe(messageContent.current);
    return () => observer.disconnect();
  }, [group.data?.id, before]);
  useEffect(() => {
    const seq = messages.data?.at(-1)?.sequence;
    if (
      !before &&
      atBottom &&
      !messages.error &&
      seq &&
      group.data &&
      seq > group.data.read_sequence
    ) {
      api(`${prefix}/groups/${id}/read`, {
        method: "PUT",
        body: { sequence: seq },
      })
        .then(() => qc.invalidateQueries({ queryKey: ["groups"] }))
        .catch((e) => setError(message(e)));
    }
  }, [
    before,
    atBottom,
    messages.data,
    messages.error,
    group.data,
    id,
    prefix,
    qc,
  ]);
  if (group.error || messages.error)
    return (
      <p role="alert">
        {message(group.error ?? messages.error)}{" "}
        无法读取群或来源，消息与引用不再展示。
      </p>
    );
  if (!group.data) return <p>读取群聊…</p>;
  const g = group.data,
    name = (uid: string) =>
      members.find((m) => m.user_id === uid)?.display_name ??
      robots.find((a) => a.id === uid)?.name ??
      uid;
  function reference(r: Reference) {
    setRefs((v) =>
      v.some((a) => a.id === r.id && a.kind === r.kind)
        ? v
        : v.length < 10
          ? [...v, r]
          : v,
    );
  }
  function groupDetails() {
    return (
      <>
        <section className="space-y-3">
          <h3 className="font-semibold">群公告</h3>
          <p className="whitespace-pre-wrap break-words text-sm leading-7 text-muted-foreground">
            {g.announcement || "暂无公告。"}
          </p>
        </section>
        <section className="space-y-3 border-t pt-5">
          <h3 className="font-semibold">参与者 · {g.participants.length}</h3>
          <ul className="space-y-3 text-sm">
            {g.participants.map((p) => (
              <li key={p.kind + p.id} className="break-words">
                {name(p.id)}
                {p.kind === "agent" ? (
                  <span className="ml-2 rounded bg-muted px-2 py-0.5 text-xs">
                    Agent
                  </span>
                ) : p.id === g.owner_id ? (
                  <span className="ml-2 text-xs text-muted-foreground">
                    群主
                  </span>
                ) : null}
              </li>
            ))}
          </ul>
        </section>
        <section className="space-y-3 border-t pt-5" aria-label="群置顶资料">
          <h3 className="font-semibold">置顶文档与附件</h3>
          {(g.references ?? []).map((r) => (
            <p
              key={r.kind + r.id}
              className="break-words text-xs leading-6 text-muted-foreground"
            >
              {r.kind === "document"
                ? `置顶文档 ${r.id} · v${r.revision}`
                : `置顶附件 ${r.id}`}
            </p>
          ))}
          {!g.references?.length && (
            <p className="text-sm text-muted-foreground">暂无置顶资料。</p>
          )}
          <Button
            variant="outline"
            onClick={() => {
              setDetailsOpen(false);
              setPinsOpen(true);
            }}
          >
            查看置顶资料
          </Button>
        </section>
        <div className="flex flex-col items-start gap-4 border-t pt-5">
          <Button
            variant="outline"
            disabled={!manage && g.owner_id !== actor}
            onClick={() => {
              if (guard.canLeave()) edit(g);
            }}
          >
            群设置
          </Button>
          <SafeLink
            className="text-sm text-primary underline underline-offset-4"
            href={`/workspace/knowledge?group=${encodeURIComponent(g.id)}`}
          >
            提炼此群讨论
          </SafeLink>
          <p className="text-xs leading-6 text-muted-foreground">
            明确提及的 Agent
            分别回复，不会自动循环；转任务仍需单独确认目标与动作。
          </p>
        </div>
      </>
    );
  }
  return (
    <div className="grid min-h-0 flex-1 grid-rows-[minmax(0,1fr)] gap-4 xl:grid-cols-[minmax(0,1fr)_16rem]">
      <div className="flex min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border bg-card">
        <header className="flex shrink-0 items-center justify-between gap-4 border-b px-5 py-4">
          <div className="min-w-0">
            <h2 className="truncate text-lg font-semibold" title={g.name}>
              {g.avatar} {g.name}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {g.participants.length} 位参与者 · 消息持久保存
            </p>
          </div>
          <Button
            variant="outline"
            onClick={() => setDetailsOpen(true)}
            className="xl:hidden"
          >
            <Info aria-hidden="true" />
            群资料
          </Button>
        </header>
        <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b bg-muted/20 px-4 py-2">
          <button
            className={button}
            disabled={messages.isFetching || (messages.data?.length ?? 0) < 50}
            onClick={() => {
              if (scroll.current)
                anchor.current = {
                  top: scroll.current.scrollTop,
                  height: scroll.current.scrollHeight,
                };
              follow.current = false;
              setAtBottom(false);
              setRetained(visibleMessages.slice(0, 150));
              setBefore(visibleMessages[0]?.sequence ?? 0);
            }}
          >
            更早消息
          </button>
          <button
            className={button}
            disabled={!before && atBottom}
            onClick={() => {
              follow.current = true;
              resetLatest.current = true;
              void qc.invalidateQueries({ queryKey: ["messages", id, 0] });
              anchor.current = null;
              setAtBottom(true);
              setRetained([]);
              setBefore(0);
              if (scroll.current)
                scroll.current.scrollTop = scroll.current.scrollHeight;
            }}
          >
            返回最新消息
          </button>
        </div>
        <div
          ref={scroll}
          role="region"
          tabIndex={0}
          aria-label="群消息"
          className="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain px-4 py-5 sm:px-6"
          onScroll={() => {
            const pane = scroll.current;
            if (pane) {
              follow.current =
                pane.scrollHeight - pane.scrollTop - pane.clientHeight < 80;
              setAtBottom(follow.current);
            }
          }}
        >
          <div ref={messageContent} className="space-y-6">
            {messages.isPending && <p role="status">正在读取消息…</p>}
            {visibleMessages.length === 0 && !messages.isPending && (
              <p className="py-12 text-center text-sm text-muted-foreground">
                还没有消息。
              </p>
            )}
            {visibleMessages.map((m) => (
              <article
                className={`min-w-0 break-words rounded-md border p-4 sm:p-5 ${m.author_id === actor ? "border-border bg-muted/35" : "border-transparent bg-card"}`}
                key={m.id}
                data-message-id={m.id}
                data-sequence={m.sequence}
              >
                <header className="text-sm text-muted-foreground">
                  {name(m.author_id)} ·{" "}
                  {new Date(m.created_at * 1000).toLocaleString()} · #
                  {m.sequence}
                  {m.reply_to_id ? " · 回复 " + m.reply_to_id : ""}
                </header>
                <Markdown source={m.body} organizationID={g.organization_id} />
                {m.references.map((r) => (
                  <p className="text-xs" key={r.kind + r.id}>
                    {r.kind === "document"
                      ? `固定文档 ${r.id} · v${r.revision}`
                      : `附件 ${r.id}`}
                  </p>
                ))}
                {m.reply_run_ids?.map((runID) => (
                  <ReplyStatus
                    key={runID}
                    runID={runID}
                    prefix={prefix}
                    name={name}
                    control={actor === m.author_id || actor === g.owner_id}
                  />
                ))}
                {m.mentions.length > 0 && (
                  <p>提及：{m.mentions.map((p) => name(p.id)).join("、")}</p>
                )}
                <button
                  type="button"
                  className={button}
                  onClick={() => setReply(m.id)}
                >
                  回复此消息
                </button>
                <SafeLink
                  className="ml-3 underline"
                  href={`/workspace/ai/tasks?group=${encodeURIComponent(g.id)}&message=${encodeURIComponent(m.id)}`}
                >
                  转为明确委托任务
                </SafeLink>
              </article>
            ))}
          </div>
        </div>
        <form
          className="max-h-[55%] shrink-0 space-y-3 overflow-y-auto border-t bg-card px-4 py-4 sm:px-5"
          onSubmit={async (e) => {
            e.preventDefault();
            if (pending || (!body.trim() && !refs.length)) return;
            setError("");
            setPending(true);
            try {
              await api(`${prefix}/groups/${id}/messages`, {
                method: "POST",
                body: {
                  body,
                  reply_to_id: reply,
                  references: refs,
                  mentions: [
                    ...mentions.map((id) => ({ id, kind: "human" })),
                    ...agentMentions.map((id) => ({ id, kind: "agent" })),
                  ],
                },
              });
              setBody("");
              setReply("");
              setRefs([]);
              setMentions([]);
              setAgentMentions([]);
              follow.current = true;
              resetLatest.current = true;
              setAtBottom(true);
              setRetained([]);
              setBefore(0);
              await qc.invalidateQueries({ queryKey: ["messages", id] });
              await qc.invalidateQueries({ queryKey: ["groups"] });
            } catch (e) {
              setError(message(e));
            } finally {
              setPending(false);
            }
          }}
        >
          {reply && (
            <p>
              回复 {reply}{" "}
              <button
                className={button}
                type="button"
                onClick={() => setReply("")}
              >
                取消回复
              </button>
            </p>
          )}
          <label className="block">
            消息
            <textarea
              className={`${input} mt-2 max-h-32 resize-y`}
              rows={3}
              aria-label="消息"
              maxLength={8000}
              placeholder="输入消息；Enter 换行，Ctrl / ⌘ + Enter 发送"
              onKeyDown={(e) => {
                if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
                  e.preventDefault();
                  e.currentTarget.form?.requestSubmit();
                }
              }}
              value={body}
              onChange={(e) => setBody(e.target.value)}
            />
          </label>
          <details className="rounded-lg border bg-muted/20 p-3">
            <summary className="cursor-pointer text-sm font-medium">
              提及与引用
              {mentions.length + agentMentions.length + refs.length > 0
                ? `（已选 ${mentions.length + agentMentions.length + refs.length}）`
                : ""}
            </summary>
            <div className="mt-4 space-y-4">
              <label className="block">
                提及人类成员
                <select
                  className={input}
                  multiple
                  value={mentions}
                  onChange={(e) =>
                    setMentions(
                      Array.from(e.target.selectedOptions, (o) => o.value),
                    )
                  }
                >
                  {g.participants
                    .filter((p) => p.kind === "human" && p.id !== actor)
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {name(p.id)}
                      </option>
                    ))}
                </select>
              </label>
              <label className="block">
                提及 Agent
                <select
                  aria-label="提及 Agent"
                  className={input}
                  multiple
                  value={agentMentions}
                  onChange={(e) =>
                    setAgentMentions(
                      Array.from(e.target.selectedOptions, (o) => o.value),
                    )
                  }
                >
                  {g.participants
                    .filter((p) => p.kind === "agent")
                    .map((p) => (
                      <option
                        key={p.id}
                        value={p.id}
                        disabled={!robots.find((a) => a.id === p.id)?.enabled}
                      >
                        {name(p.id)}
                      </option>
                    ))}
                </select>
              </label>
              <p className="text-xs">
                每个明确提及的 Agent 独立回复；无自动 Agent
                循环。消息转任务必须另外确认
                Agent、目标和动作，回复不能自行变成业务委托。
              </p>
              {refs.map((r) => (
                <p className="text-xs" key={r.kind + r.id}>
                  {r.kind} {r.id}
                  {r.revision ? ` @v${r.revision}` : ""}{" "}
                  <button
                    type="button"
                    className={button}
                    onClick={() => setRefs((v) => v.filter((a) => a !== r))}
                  >
                    移除引用
                  </button>
                </p>
              ))}
              <div className="flex gap-2">
                <button
                  type="button"
                  className={button}
                  disabled={refs.length >= 10}
                  onClick={() => setPicker(!picker)}
                >
                  引用附件
                </button>
                <button
                  type="button"
                  className={button}
                  disabled={refs.length >= 10}
                  onClick={() => setDocs(!docs)}
                >
                  引用固定文档版本
                </button>
              </div>
              {picker && (
                <AssetPicker
                  organization={g.organization_id}
                  onClose={() => setPicker(false)}
                  onPick={(a) => {
                    reference({ kind: "file", id: a.id, revision: 0 });
                    setPicker(false);
                  }}
                />
              )}
              {docs && (
                <div className={panel}>
                  {documents.error && (
                    <p role="alert">{message(documents.error)}</p>
                  )}
                  {documents.data?.map((d) => (
                    <button
                      className={`${button} block`}
                      type="button"
                      key={d.id}
                      onClick={() => {
                        reference({
                          kind: "document",
                          id: d.id,
                          revision: d.revision,
                        });
                        setDocs(false);
                      }}
                    >
                      {d.title} · v{d.revision}
                    </button>
                  ))}
                  <button
                    type="button"
                    className={button}
                    disabled={!docOffset}
                    onClick={() => setDocOffset(Math.max(0, docOffset - 50))}
                  >
                    上一页文档
                  </button>
                  <button
                    type="button"
                    className={button}
                    disabled={documents.data?.length !== 50}
                    onClick={() => setDocOffset(docOffset + 50)}
                  >
                    下一页文档
                  </button>
                </div>
              )}
            </div>
          </details>
          {error && <p role="alert">{error} 输入已保留，未自动重发。</p>}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span className="text-xs text-muted-foreground">
              {body.length} / 8000 · {refs.length} 个引用
            </span>
            <button
              className={`${button} inline-flex items-center gap-2 border-primary bg-primary text-primary-foreground`}
              disabled={pending || (!body.trim() && !refs.length)}
            >
              <Send className="size-4" aria-hidden="true" />
              {pending ? "发送中…" : "发送消息"}
            </button>
          </div>
        </form>
      </div>
      <aside className="hidden min-h-0 space-y-6 overflow-y-auto rounded-lg border bg-card p-5 xl:block">
        {groupDetails()}
      </aside>
      <Sheet open={detailsOpen} onOpenChange={setDetailsOpen}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-md">
          <SheetHeader className="p-5">
            <SheetTitle>群资料</SheetTitle>
            <SheetDescription>
              公告、参与者和置顶资源；不改变原有读取权限。
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-6 px-5 pb-8">{groupDetails()}</div>
        </SheetContent>
      </Sheet>
      <Sheet
        open={pinsOpen}
        onOpenChange={(open) => {
          if (open || guard.canLeave()) setPinsOpen(open);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader className="p-5">
            <SheetTitle>群置顶资料</SheetTitle>
            <SheetDescription>
              独立管理固定文档版本与附件，修改仍需原有权限和 CAS。
            </SheetDescription>
          </SheetHeader>
          <div className="px-5 pb-8">
            <GroupResources
              key={g.id}
              group={g}
              prefix={prefix}
              manage={manage || g.owner_id === actor}
            />
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
