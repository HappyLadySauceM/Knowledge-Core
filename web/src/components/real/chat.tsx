"use client";
import { useEffect, useState } from "react";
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
const panel = "space-y-3 rounded-xl border p-4",
  button = "rounded-md border px-3 py-2 text-sm disabled:opacity-40",
  input = "w-full rounded-md border bg-background p-2";
export function Chat() {
  const { organization, user } = useOrganization(),
    [search, setSearch] = useState(""),
    [offset, setOffset] = useState(0),
    [selected, setSelected] = useState(""),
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
  return (
    <main className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold">群聊</h1>
        <p className="text-sm text-muted-foreground">
          真实持久消息；明确提及 Agent
          后分别进入共享队列，回复不持有业务写权限。
        </p>
      </header>
      <div className="grid gap-4 lg:grid-cols-[18rem_1fr]">
        <aside className={panel}>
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
              if (guard.canLeave()) setEditing(null);
            }}
          >
            新建群聊
          </button>
          {groups.error && <p role="alert">{message(groups.error)}</p>}
          {groups.data?.length === 0 && <p>没有可读群聊。</p>}
          {groups.data?.map((g) => (
            <button
              className={`${button} block w-full text-left`}
              key={g.id}
              aria-pressed={selected === g.id}
              onClick={() => {
                if (guard.canLeave()) {
                  setSelected(g.id);
                  setEditing(undefined);
                }
              }}
            >
              {g.avatar} {g.name}
              {g.last_sequence > g.read_sequence ? " · 有未读" : ""}
            </button>
          ))}
          <div className="flex gap-2">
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
        </aside>
        <section>
          {editing !== undefined ? (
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
            <p className={panel}>选择群聊，或新建真实群聊。</p>
          )}
        </section>
      </div>
    </main>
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
  useEffect(() => {
    const seq = messages.data?.at(-1)?.sequence;
    if (
      !before &&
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
  }, [before, messages.data, messages.error, group.data, id, prefix, qc]);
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
  return (
    <div className="space-y-4">
      <header className={panel}>
        <h2 className="text-xl font-semibold">
          {g.avatar} {g.name}
        </h2>
        <p className="whitespace-pre-wrap">{g.announcement}</p>
        <p className="text-sm">
          参与者：
          {g.participants
            .map((p) => name(p.id) + (p.kind === "agent" ? "（Agent）" : ""))
            .join("、")}
        </p>
        <button
          className={button}
          disabled={!manage && g.owner_id !== actor}
          onClick={() => {
            if (guard.canLeave()) edit(g);
          }}
        >
          群设置
        </button>
        <SafeLink
          href={`/workspace/knowledge?group=${encodeURIComponent(g.id)}`}
        >
          提炼此群讨论
        </SafeLink>
      </header>
      <GroupResources
        key={g.id}
        group={g}
        prefix={prefix}
        manage={manage || g.owner_id === actor}
      />
      <div className="flex gap-2">
        <button
          className={button}
          disabled={messages.data?.length !== 50}
          onClick={() => setBefore(messages.data?.[0]?.sequence ?? 0)}
        >
          更早消息
        </button>
        <button
          className={button}
          disabled={!before}
          onClick={() => setBefore(0)}
        >
          返回最新消息
        </button>
      </div>
      <div className={panel} aria-label="群消息">
        {messages.data?.length === 0 && <p>还没有消息。</p>}
        {messages.data?.map((m) => (
          <article className="border-b pb-3" key={m.id}>
            <header className="text-sm text-muted-foreground">
              {name(m.author_id)} ·{" "}
              {new Date(m.created_at * 1000).toLocaleString()} · #{m.sequence}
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
      <form
        className={panel}
        onSubmit={async (e) => {
          e.preventDefault();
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
            className={input}
            maxLength={8000}
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        </label>
        <label className="block">
          提及人类成员
          <select
            className={input}
            multiple
            value={mentions}
            onChange={(e) =>
              setMentions(Array.from(e.target.selectedOptions, (o) => o.value))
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
            {documents.error && <p role="alert">{message(documents.error)}</p>}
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
        {error && <p role="alert">{error} 输入已保留，未自动重发。</p>}
        <button
          className={button}
          disabled={pending || (!body.trim() && !refs.length)}
        >
          发送消息
        </button>
      </form>
    </div>
  );
}
