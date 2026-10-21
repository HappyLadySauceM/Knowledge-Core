"use client";
import {
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type FormEvent,
} from "react";
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization, useSession } from "@/lib/api/queries";
import type {
  Article,
  Member,
  Page,
  AgentConfiguration,
} from "@/lib/api/types";
import type {
  KnowledgeDomain,
  KnowledgeEntry,
  KnowledgeSkill,
  KnowledgeCandidate,
  KnowledgeContent,
  KnowledgeSource,
  KnowledgeVersion,
  KnowledgeFeedback,
  KnowledgeExtraction,
  KnowledgeExtractionConfiguration,
  KnowledgeQuietWindow,
} from "@/lib/api/knowledge";
import { emptyKnowledgeContent } from "@/lib/api/knowledge";
import { Button } from "../ui/button";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "../ui/tabs";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../ui/sheet";
import { Badge } from "../ui/badge";
import { Card } from "../ui/card";
import { BookOpen, Layers3, Sparkles } from "lucide-react";
import { SafeLink, useGuard } from "@/components/providers";
import { Markdown } from "@/components/markdown";
type Group = { id: string; name: string };
type GroupMessage = {
  id: string;
  sequence: number;
  body: string;
  references: KnowledgeSource["references"];
};
const field =
    "mt-2 w-full rounded-lg border border-input bg-background px-3 py-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/20",
  button =
    "min-h-11 rounded-lg border border-input bg-background px-4 py-2 text-sm font-medium transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/30 disabled:pointer-events-none disabled:opacity-50";
function statusName(value: string) {
  return (
    (
      {
        pending: "待审核",
        accepted: "已接受",
        rejected: "已驳回",
        merged: "已合并",
        active: "启用中",
        disabled: "已停用",
      } as Record<string, string>
    )[value] ?? value
  );
}
function useAction(prefix: string) {
  const qc = useQueryClient(),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    [busy, setBusy] = useState(false);
  async function run<T>(
    path: string,
    body: unknown,
    after?: (value: T) => void,
    method = "POST",
  ) {
    setBusy(true);
    setError("");
    setStatus("");
    try {
      const value = await api<T>(prefix + path, { method, body });
      after?.(value);
      await qc.invalidateQueries({ queryKey: [prefix] });
      setStatus("已保存。未自动发布。");
      return value;
    } catch (e) {
      setError(message(e));
      return undefined;
    } finally {
      setBusy(false);
    }
  }
  return {
    run,
    busy,
    error,
    status,
    report: (e: unknown) => {
      setError(message(e));
    },
    clear: () => {
      setError("");
      setStatus("");
    },
  };
}
function Notice({ action }: { action: ReturnType<typeof useAction> }) {
  return (
    <>
      {action.error && (
        <p role="alert">
          {action.error} 本地输入未丢弃；请核对当前版本再重试。
        </p>
      )}
      {action.status && <p role="status">{action.status}</p>}
    </>
  );
}
function useDirty(dirty: boolean, source: string) {
  const guard = useGuard();
  useEffect(() => {
    guard.setDirty(dirty, source);
    return () => guard.setDirty(false, source);
  }, [dirty, source, guard]);
  return guard;
}
// Match keyboard orientation to the responsive navigation without duplicating tabs.
// 响应式导航同步键盘方向，不重复挂载页签及编辑状态。
function subscribeKnowledgeLayout(notify: () => void) {
  const media = window.matchMedia("(min-width: 1024px)");
  media.addEventListener("change", notify);
  return () => media.removeEventListener("change", notify);
}
function knowledgeWideLayout() {
  return window.matchMedia("(min-width: 1024px)").matches;
}
function knowledgeServerLayout() {
  return false;
}
export function Knowledge({ sourceGroupID = "" }: { sourceGroupID?: string }) {
  const { organization, user, organizations } = useOrganization(),
    session = useSession(),
    [tab, setTab] = useState(sourceGroupID ? "extraction" : "entries"),
    guard = useGuard(),
    wide = useSyncExternalStore(
      subscribeKnowledgeLayout,
      knowledgeWideLayout,
      knowledgeServerLayout,
    );
  const isPending = user.isPending || (!user.error && organizations.isPending),
    error = user.error || organizations.error;
  if (isPending) return <p role="status">正在读取知识工作区…</p>;
  if (error) return <p role="alert">{message(error)}</p>;
  if (!organization || !session.data) return <p>请先登录。</p>;
  const root = organizationPath(organization.id),
    prefix = root + "/knowledge";
  return (
    <Tabs
      className="min-w-0 flex-col gap-6"
      orientation={wide ? "vertical" : "horizontal"}
      value={tab}
      onValueChange={(next) => {
        if (guard.canLeave()) setTab(next);
      }}
    >
      <header className="space-y-3">
        <h1 className="flex items-center gap-3 text-2xl font-semibold">
          <BookOpen className="size-6 text-primary" aria-hidden="true" />
          领域知识与 Skill
        </h1>
        <p className="max-w-3xl text-sm leading-7 text-muted-foreground">
          正式知识与草稿文档同步保存，默认审核；本页人工录入不代表模型提炼。
          提炼视图可触发真实后台执行，Agent 使用固定的 Skill 与知识版本。
        </p>
      </header>
      <Card className="lg:grid lg:grid-cols-[190px_minmax(0,1fr)]">
        <aside
          aria-label="知识分类"
          className="min-w-0 overflow-x-auto border-b bg-muted/20 p-4 lg:border-r lg:border-b-0"
        >
          <p className="mb-4 hidden px-3 text-xs font-medium text-muted-foreground lg:block">
            知识工作区
          </p>
          <TabsList
            className="h-auto w-max min-w-full justify-start gap-2 rounded-none bg-transparent p-0 lg:w-full lg:min-w-0"
            aria-label="知识视图"
          >
            {[
              ["entries", "知识"],
              ["candidates", "候选审核"],
              ["skills", "Skill"],
              ["domains", "领域设置"],
              ["extraction", "提炼"],
            ].map(([id, label]) => (
              <TabsTrigger
                key={id}
                value={id}
                className="min-h-11 flex-none justify-start px-4 data-[state=active]:border-border data-[state=active]:bg-card data-[state=active]:shadow-none"
              >
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
        </aside>
        <TabsContent value={tab} className="min-w-0 p-5 sm:p-6">
          {tab === "domains" ? (
            <Domains
              prefix={prefix}
              root={root}
              actor={session.data.id}
              manage={organization.role !== "member"}
            />
          ) : tab === "extraction" ? (
            <Extraction
              sourceGroupID={sourceGroupID}
              prefix={prefix}
              root={root}
              manage={organization.role === "owner"}
            />
          ) : (
            <Catalog
              key={tab}
              kind={tab as "entries" | "candidates" | "skills"}
              prefix={prefix}
              root={root}
              organization={organization.id}
            />
          )}
        </TabsContent>
      </Card>
    </Tabs>
  );
}
function Picker({
  prefix,
  path,
  value,
  onChange,
  label,
  domain = "",
}: {
  prefix: string;
  path: string;
  value: string;
  onChange: (v: string) => void;
  label: string;
  domain?: string;
}) {
  const q = useInfiniteQuery({
    queryKey: [prefix, "picker", path, domain],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      api<
        {
          id: string;
          name?: string;
          title?: string;
          content?: KnowledgeContent;
          archived?: boolean;
          revision?: number;
        }[]
      >(
        `${prefix}/${path}?offset=${pageParam}&limit=50&domain_id=${encodeURIComponent(domain)}`,
        { signal },
      ),
    getNextPageParam: (last, pages) =>
      last.length === 50 ? pages.length * 50 : undefined,
  });
  return (
    <div>
      <label>
        {label}
        <select
          aria-label={label}
          className={field}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          <option value="">请选择/不指定</option>
          {q.data?.pages.flat().map((v) => (
            <option key={v.id} value={v.id}>
              {v.name || v.title || v.content?.conclusion.slice(0, 70) || v.id}
              {v.archived ? "（已归档）" : ""}
              {v.revision ? ` · v${v.revision}` : ""}
            </option>
          ))}
        </select>
      </label>
      {q.error && <p role="alert">{message(q.error)}</p>}
      {q.hasNextPage && (
        <button
          type="button"
          className={button}
          onClick={() => q.fetchNextPage()}
        >
          加载更多{label}
        </button>
      )}
    </div>
  );
}
function Sources({ values }: { values: KnowledgeSource[] }) {
  return (
    <details>
      <summary>来源（{values.length} 组）</summary>
      {values.map((s, i) => (
        <div key={i} className="border p-2">
          <SafeLink href={`/workspace/ai?group=${s.group_id}`}>
            来源群 {s.group_id}
          </SafeLink>
          <p className="break-all">消息：{s.message_ids.join("、")}</p>
          {s.references.map((r) => (
            <p key={r.kind + r.id + r.revision}>
              {r.kind === "document"
                ? `文档 ${r.id} · 固定 v${r.revision}`
                : `附件 ${r.id} · 最新字节`}
            </p>
          ))}
        </div>
      ))}
    </details>
  );
}
function Content({
  value,
  organization,
}: {
  value: KnowledgeContent;
  organization: string;
}) {
  return (
    <div className="space-y-3">
      {[
        ["结论", value.conclusion],
        ["证据", value.evidence],
        ["适用范围", value.scope],
        ["示例", value.example],
      ].map(([label, text]) => (
        <section key={label}>
          <h3 className="font-semibold">{label}</h3>
          <Markdown source={text} organizationID={organization} />
        </section>
      ))}
      {value.questions.length > 0 && (
        <p>未决问题：{value.questions.join("；")}</p>
      )}
      {value.fragments.map((f) => (
        <details key={f.id}>
          <summary>{f.title}</summary>
          <Markdown source={f.text} organizationID={organization} />
          <p>证据消息：{f.source_message_ids.join("、")}</p>
        </details>
      ))}
    </div>
  );
}
function ContentFields({
  value,
  onChange,
}: {
  value: KnowledgeContent;
  onChange: (v: KnowledgeContent) => void;
}) {
  return (
    <fieldset className="space-y-3">
      {(
        [
          ["conclusion", "结论"],
          ["evidence", "证据"],
          ["scope", "适用范围"],
          ["example", "示例"],
        ] as const
      ).map(([key, label]) => (
        <label className="block" key={key}>
          {label}
          <textarea
            className={field}
            aria-label={label}
            value={value[key]}
            onChange={(e) => onChange({ ...value, [key]: e.target.value })}
            rows={key === "conclusion" ? 4 : 2}
          />
        </label>
      ))}
      <label className="block">
        未决问题（每行一项）
        <textarea
          className={field}
          value={value.questions.join("\n")}
          onChange={(e) =>
            onChange({
              ...value,
              questions: e.target.value.split("\n").filter(Boolean),
            })
          }
        />
      </label>
      {value.fragments.map((f, index) => (
        <fieldset key={f.id} className="border p-2">
          <legend>片段 {index + 1}</legend>
          <input
            aria-label={`片段 ${index + 1} 标题`}
            className={field}
            value={f.title}
            onChange={(e) =>
              onChange({
                ...value,
                fragments: value.fragments.map((v, i) =>
                  i === index ? { ...v, title: e.target.value } : v,
                ),
              })
            }
          />
          <textarea
            aria-label={`片段 ${index + 1} 正文`}
            className={field}
            value={f.text}
            onChange={(e) =>
              onChange({
                ...value,
                fragments: value.fragments.map((v, i) =>
                  i === index ? { ...v, text: e.target.value } : v,
                ),
              })
            }
          />
        </fieldset>
      ))}
    </fieldset>
  );
}
function Extraction({
  prefix,
  root,
  manage,
  sourceGroupID,
}: {
  sourceGroupID: string;
  prefix: string;
  root: string;
  manage: boolean;
}) {
  const [offset, setOffset] = useState(0),
    [groupID, setGroupID] = useState(sourceGroupID),
    [requestBusy, setRequestBusy] = useState(false),
    [requestError, setRequestError] = useState(""),
    [requestStatus, setRequestStatus] = useState(""),
    qc = useQueryClient(),
    config = useQuery({
      queryKey: [prefix, "extraction-config"],
      queryFn: ({ signal }) =>
        api<KnowledgeExtractionConfiguration>(
          `${prefix}/extraction/configuration`,
          { signal },
        ),
    }),
    groups = useQuery({
      queryKey: [root, "groups"],
      queryFn: ({ signal }) =>
        api<Group[]>(`${root}/groups?offset=0&limit=50`, { signal }),
    }),
    extractions = useQuery({
      queryKey: [prefix, "extractions", offset],
      refetchInterval: 2000,
      queryFn: ({ signal }) =>
        api<KnowledgeExtraction[]>(
          `${prefix}/extractions?limit=20&offset=${offset}`,
          { signal },
        ),
    });
  async function requestExtraction() {
    if (!groupID) return;
    setRequestBusy(true);
    setRequestError("");
    setRequestStatus("");
    try {
      await api<KnowledgeExtraction>(`${prefix}/extractions`, {
        method: "POST",
        body: { group_id: groupID, trigger: "manual" },
      });
      setRequestStatus("已提交提炼，等待后台执行。");
      await qc.invalidateQueries({
        queryKey: [prefix, "extractions"],
      });
    } catch (e) {
      setRequestError(message(e));
    } finally {
      setRequestBusy(false);
    }
  }
  return (
    <div className="space-y-6 [&_form]:space-y-5 [&_form]:rounded-xl [&_form]:border [&_form]:bg-card [&_form]:p-6 sm:[&_form]:p-8">
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Sparkles className="size-4" aria-hidden="true" />
        真实后台执行 · 固定消息范围 · 默认审核
      </div>
      {manage &&
        (config.data ? (
          <ExtractionConfigForm
            prefix={prefix}
            root={root}
            value={config.data}
          />
        ) : (
          <ReadState query={config} />
        ))}
      <form
        className="space-y-2 border p-3"
        onSubmit={(e) => {
          e.preventDefault();
          requestExtraction();
        }}
      >
        <h2 className="text-lg font-semibold">发起提炼</h2>
        <label>
          群
          <select
            className={field}
            aria-label="提炼群"
            value={groupID}
            onChange={(e) => setGroupID(e.target.value)}
          >
            <option value="">请选择群</option>
            {sourceGroupID &&
              !groups.data?.some((v) => v.id === sourceGroupID) && (
                <option value={sourceGroupID}>来源群 {sourceGroupID}</option>
              )}
            {groups.data?.map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
        </label>
        <p className="text-muted-foreground">
          需要站点已配置提炼 Agent；手工触发会立即排入后台，安静窗口需静默 10
          分钟后才可触发。
        </p>
        <Button
          disabled={requestBusy || !groupID}
          onClick={() => requestExtraction()}
          type="button"
        >
          手工提炼选中群
        </Button>
        {requestError ? <p role="alert">{requestError}</p> : null}
        {requestStatus ? <p>{requestStatus}</p> : null}
      </form>
      {groupID && (
        <QuietWindowForm key={groupID} prefix={prefix} groupID={groupID} />
      )}
      <div className="space-y-4 border-t pt-6">
        <h2 className="text-lg font-semibold">提炼记录</h2>
        {!extractions.isPending &&
          !extractions.error &&
          extractions.data?.length === 0 && (
            <p className="rounded-xl border border-dashed p-6 text-sm text-muted-foreground">
              尚无当前可读的提炼记录；手工触发不会跳过审核与来源校验。
            </p>
          )}
        <ReadState query={extractions} />
        {!extractions.error &&
          extractions.data?.map((v) => (
            <article
              key={v.id}
              className="space-y-3 rounded-xl border bg-card p-5 [&_p]:break-words [&_p]:text-sm [&_p]:leading-7 [&_p]:text-muted-foreground"
            >
              <h3>
                {v.trigger === "quiet" ? "安静窗口" : "手工"} · {v.status} ·
                消息 {v.after + 1}–{v.through}
              </h3>
              <p>
                发起人 {v.initiator_id} · Agent {v.agent_id}
                {v.run_id ? ` · 执行 ${v.run_id}` : ""}
              </p>
              {v.failure ? <p role="alert">失败原因：{v.failure}</p> : null}
              {v.candidate_ids.length > 0 ? (
                <p>候选：{v.candidate_ids.join("、")}</p>
              ) : null}
            </article>
          ))}
        <Paging
          offset={offset}
          setOffset={setOffset}
          count={extractions.data?.length || 0}
        />
      </div>
    </div>
  );
}
function ExtractionConfigForm({
  prefix,
  root,
  value,
}: {
  prefix: string;
  root: string;
  value: KnowledgeExtractionConfiguration;
}) {
  const qc = useQueryClient(),
    [agentID, setAgentID] = useState(value.agent_id || ""),
    [dirty, setDirty] = useState(false),
    [expected, setExpected] = useState(value.version),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    agents = useQuery({
      queryKey: [root, "agents"],
      queryFn: ({ signal }) =>
        api<AgentConfiguration[]>(`${root}/agents?limit=50`, { signal }),
    });
  useDirty(dirty, "extraction-configuration");
  return (
    <form
      className="space-y-2 border p-3"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        setStatus("");
        try {
          const v = await api<KnowledgeExtractionConfiguration>(
            `${prefix}/extraction/configuration`,
            {
              method: "POST",
              body: { agent_id: agentID, expected_version: expected },
            },
          );
          setAgentID(v.agent_id);
          setExpected(v.version);
          setStatus("配置已保存。");
          setDirty(false);
          await qc.invalidateQueries({
            queryKey: [prefix, "extraction-config"],
          });
        } catch (e) {
          setError(message(e));
        } finally {
          setBusy(false);
        }
      }}
    >
      <h2 className="text-lg font-semibold">站点提炼 Agent</h2>
      <label>
        提炼 Agent
        <select
          className={field}
          aria-label="提炼 Agent"
          value={agentID}
          onChange={(e) => {
            setAgentID(e.target.value);
            setDirty(true);
          }}
        >
          <option value="">请选择 Agent</option>
          {agents.data?.map((v) => (
            <option key={v.id} value={v.id}>
              {v.name}
            </option>
          ))}
        </select>
      </label>
      <p>
        当前版本 v{expected}
        {value.updated_by ? ` · 由 ${value.updated_by} 维护` : ""}
      </p>
      {error ? (
        <p role="alert">{error}</p>
      ) : status ? (
        <p role="status">{status}</p>
      ) : (
        <p className="text-muted-foreground">
          保存后需重新进入或刷新以同步服务器版本。
        </p>
      )}
      <Button disabled={busy}>保存提炼配置</Button>
    </form>
  );
}
function QuietWindowForm({
  prefix,
  groupID,
}: {
  prefix: string;
  groupID: string;
}) {
  const [enabled, setEnabled] = useState(false),
    [dirty, setDirty] = useState(false),
    [expected, setExpected] = useState(0),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    q = useQuery({
      queryKey: [prefix, "quiet-window", groupID],
      queryFn: ({ signal }) =>
        api<KnowledgeQuietWindow>(`${prefix}/groups/${groupID}/quiet-window`, {
          signal,
        }),
    });
  useDirty(dirty, "quiet-window-configuration");
  if (q.isPending) return <p role="status">正在读取安静窗口…</p>;
  if (q.error) return <p role="alert">{message(q.error)}</p>;
  if (expected === 0) {
    setEnabled(q.data.enabled);
    setExpected(q.data.version);
  }
  return (
    <form
      className="space-y-2 border p-3"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        setStatus("");
        try {
          const v = await api<KnowledgeQuietWindow>(
            `${prefix}/groups/${groupID}/quiet-window`,
            {
              method: "PUT",
              body: { enabled, expected_version: expected },
            },
          );
          setEnabled(v.enabled);
          setExpected(v.version);
          setStatus(v.enabled ? "已开启安静窗口" : "已关闭安静窗口");
          setDirty(false);
        } catch (e) {
          setError(message(e));
        } finally {
          setBusy(false);
        }
      }}
    >
      <h2 className="text-lg font-semibold">群安静窗口</h2>
      <p>
        开启后，群内人类消息停止 10 分钟才允许后台提炼；需先在上方配置站点提炼
        Agent，仅群主可修改。
      </p>
      <label>
        <input
          type="checkbox"
          checked={enabled}
          onChange={(e) => {
            setEnabled(e.target.checked);
            setDirty(true);
          }}
        />
        启用安静窗口（版本 v{expected}
        {q.data.authorizer_id ? ` · 授权人 ${q.data.authorizer_id}` : ""}）
      </label>
      {error ? <p role="alert">{error}</p> : null}
      {status ? <p role="status">{status}</p> : null}
      <Button disabled={busy}>保存安静窗口</Button>
    </form>
  );
}
function Domains({
  prefix,
  root,
  actor,
  manage,
}: {
  prefix: string;
  root: string;
  actor: string;
  manage: boolean;
}) {
  const [offset, setOffset] = useState(0),
    [edit, setEdit] = useState<KnowledgeDomain | null | undefined>(),
    guard = useGuard(),
    q = useQuery({
      queryKey: [prefix, "domains", offset],
      queryFn: ({ signal }) =>
        api<KnowledgeDomain[]>(`${prefix}/domains?limit=50&offset=${offset}`, {
          signal,
        }),
    });
  return (
    <div className="space-y-4">
      {manage && (
        <button
          className={button}
          onClick={() => {
            if (guard.canLeave()) setEdit(null);
          }}
        >
          新建领域
        </button>
      )}
      <Sheet
        open={edit !== undefined}
        onOpenChange={(open) => {
          if (!open && guard.canLeave()) setEdit(undefined);
        }}
      >
        <SheetContent
          side="right"
          className="w-full overflow-y-auto sm:max-w-2xl"
        >
          <SheetHeader>
            <SheetTitle>领域配置</SheetTitle>
            <SheetDescription>
              维护别名、维护人及自动应用策略；仍以固定来源、版本和后端条件为准。
            </SheetDescription>
          </SheetHeader>
          {edit !== undefined && (
            <DomainForm
              key={edit?.id || "new"}
              value={edit}
              actor={actor}
              prefix={prefix}
              root={root}
              close={() => setEdit(undefined)}
            />
          )}
        </SheetContent>
      </Sheet>
      <ReadState query={q} />
      {!q.error &&
        q.data?.map((v) => (
          <article
            key={v.id}
            className="space-y-4 rounded-xl border bg-card p-6"
          >
            <h2 className="text-lg font-semibold">
              {v.name} · v{v.version}
              {v.archived ? " · 已归档" : ""}
            </h2>
            <p>{v.description}</p>
            <p>
              别名：{v.aliases.join("、")} · 策略：{v.policy}
            </p>
            {(manage || v.maintainers.includes(actor)) && (
              <button
                className={button}
                onClick={() => {
                  if (guard.canLeave()) setEdit(v);
                }}
              >
                编辑领域 {v.name}
              </button>
            )}
          </article>
        ))}
      <Paging
        offset={offset}
        setOffset={setOffset}
        count={q.data?.length || 0}
      />
    </div>
  );
}
function DomainForm({
  value,
  actor,
  prefix,
  root,
  close,
}: {
  value: KnowledgeDomain | null;
  actor: string;
  prefix: string;
  root: string;
  close: () => void;
}) {
  const [name, setName] = useState(value?.name || ""),
    [description, setDescription] = useState(value?.description || ""),
    [aliases, setAliases] = useState(value?.aliases.join("\n") || ""),
    [maintainers, setMaintainers] = useState(value?.maintainers || [actor]),
    [policy, setPolicy] = useState(value?.policy || "review"),
    [archived, setArchived] = useState(value?.archived || false),
    action = useAction(prefix),
    guard = useDirty(true, "domain-editor"),
    members = useInfiniteQuery({
      queryKey: [prefix, "maintainers"],
      initialPageParam: 0,
      queryFn: ({ pageParam, signal }) =>
        api<Page<Member>>(`${root}/members?offset=${pageParam}&limit=50`, {
          signal,
        }),
      getNextPageParam: (last) =>
        last.offset + last.items.length < last.total
          ? last.offset + last.items.length
          : undefined,
    });
  async function save(e: FormEvent) {
    e.preventDefault();
    await action.run<KnowledgeDomain>(
      `/domains${value ? `/${value.id}` : ""}`,
      {
        name,
        description,
        aliases: aliases.split("\n").filter(Boolean),
        maintainers,
        policy,
        archived,
        expected_version: value?.version || 0,
      },
      () => {
        guard.setDirty(false, "domain-editor");
        close();
      },
      value ? "PATCH" : "POST",
    );
  }
  return (
    <form onSubmit={save} className="space-y-3 border p-4">
      <h2 className="font-semibold">{value ? "编辑领域" : "新建领域"}</h2>
      <label className="block">
        领域名称
        <input
          required
          className={field}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label className="block">
        领域说明
        <textarea
          aria-label="领域说明"
          className={field}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </label>
      <label className="block">
        别名（每行一项）
        <textarea
          aria-label="别名（每行一项）"
          className={field}
          value={aliases}
          onChange={(e) => setAliases(e.target.value)}
        />
      </label>
      <fieldset>
        <legend>维护人</legend>
        {members.data?.pages
          .flatMap((p) => p.items)
          .filter((m) => m.status === "active")
          .map((m) => (
            <label className="block" key={m.user_id}>
              <input
                type="checkbox"
                checked={maintainers.includes(m.user_id)}
                onChange={(e) =>
                  setMaintainers(
                    e.target.checked
                      ? [...maintainers, m.user_id]
                      : maintainers.filter((id) => id !== m.user_id),
                  )
                }
              />
              {m.display_name} · {m.email}
            </label>
          ))}
        {members.hasNextPage && (
          <button type="button" onClick={() => members.fetchNextPage()}>
            加载更多维护人
          </button>
        )}
      </fieldset>
      <label className="block">
        审核策略
        <select
          className={field}
          value={policy}
          onChange={(e) =>
            setPolicy(e.target.value as KnowledgeDomain["policy"])
          }
        >
          <option value="review">全部审核（默认）</option>
          <option value="knowledge">知识自动，Skill 待审</option>
          <option value="automatic">满足全部安全条件才自动</option>
        </select>
      </label>
      <p>
        默认全部审核。自动策略仅处理空知识基线、单条人类原话且结论/证据/例子逐字一致、范围为当前领域的可证明候选；原提炼人仍须有维护权限。
        既有知识、推断、未决问题或基线变化均保留人工审核。不会自动发布或为 Agent
        勾选 Skill。
      </p>
      <label>
        <input
          type="checkbox"
          checked={archived}
          onChange={(e) => setArchived(e.target.checked)}
        />
        归档领域
      </label>
      <Notice action={action} />
      <button className={button} disabled={action.busy}>
        保存领域
      </button>
      <button
        type="button"
        className={button}
        onClick={() => {
          if (guard.canLeave()) close();
        }}
      >
        取消领域编辑
      </button>
    </form>
  );
}
function ReadState({
  query,
}: {
  query: { isPending: boolean; error: Error | null };
}) {
  return query.error ? (
    <p role="alert">{message(query.error)}</p>
  ) : query.isPending ? (
    <p role="status">正在读取…</p>
  ) : null;
}
function Paging({
  offset,
  setOffset,
  count,
}: {
  offset: number;
  setOffset: (v: number) => void;
  count: number;
}) {
  return (
    <div className="flex gap-2">
      <button
        className={button}
        disabled={!offset}
        onClick={() => setOffset(Math.max(0, offset - 50))}
      >
        上一页
      </button>
      <span>第 {offset / 50 + 1} 页</span>
      <button
        className={button}
        disabled={count < 50}
        onClick={() => setOffset(offset + 50)}
      >
        下一页
      </button>
    </div>
  );
}
function Catalog({
  kind,
  prefix,
  root,
  organization,
}: {
  kind: "entries" | "candidates" | "skills";
  prefix: string;
  root: string;
  organization: string;
}) {
  const [offset, setOffset] = useState(0),
    [search, setSearch] = useState(""),
    [applied, setApplied] = useState(""),
    [domain, setDomain] = useState(""),
    [status, setStatus] = useState(""),
    [selected, setSelected] = useState(""),
    [create, setCreate] = useState(false),
    guard = useGuard(),
    q = useQuery({
      queryKey: [prefix, kind, offset, applied, domain, status],
      queryFn: ({ signal }) =>
        api<(KnowledgeEntry | KnowledgeCandidate | KnowledgeSkill)[]>(
          `${prefix}/${kind}?${new URLSearchParams({ offset: String(offset), limit: "50", q: applied, domain_id: domain, status })}`,
          { signal },
        ),
      refetchInterval: 5000,
    });
  function choose(id: string) {
    if (guard.canLeave()) {
      setCreate(false);
      setSelected(id);
    }
  }
  return (
    <div className="space-y-4">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          setOffset(0);
          setApplied(search);
        }}
        className="grid items-end gap-4 border-b pb-5 sm:grid-cols-3"
      >
        <label>
          查找知识或 Skill
          <input
            className={field}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
        <Picker
          prefix={prefix}
          path="domains"
          label="筛选领域"
          value={domain}
          onChange={(v) => {
            setDomain(v);
            setOffset(0);
          }}
        />
        <label>
          状态
          <select
            className={field}
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">全部</option>
            {(kind === "candidates"
              ? ["pending", "accepted", "rejected", "merged"]
              : ["active", "disabled"]
            ).map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
        </label>
        <button className={button}>查找</button>
      </form>
      {kind !== "entries" && (
        <button
          className={button}
          onClick={() => {
            if (guard.canLeave()) {
              setSelected("");
              setCreate(true);
            }
          }}
        >
          {kind === "candidates" ? "人工录入候选" : "新建 Skill"}
        </button>
      )}
      <ReadState query={q} />
      {!q.error && q.data?.length === 0 && <p>暂无可读数据。</p>}
      <ul className="divide-y border-y">
        {!q.error &&
          q.data?.map((v) => (
            <li className="min-w-0 space-y-3 py-5" key={v.id}>
              <button
                className="break-words text-left font-semibold underline-offset-4 hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                onClick={() => choose(v.id)}
              >
                {"title" in v
                  ? v.title
                  : "name" in v
                    ? v.name
                    : v.content.conclusion.slice(0, 120)}
              </button>
              <p className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <Badge variant="outline">{statusName(v.status)}</Badge> v
                {v.version}
                {"revision" in v
                  ? ` / 正文 v${v.revision}`
                  : "knowledge_applied" in v && v.knowledge_applied
                    ? " · 知识已生效，Skill 待审"
                    : ""}
              </p>
            </li>
          ))}
      </ul>
      <Paging
        offset={offset}
        setOffset={setOffset}
        count={q.data?.length || 0}
      />
      <Sheet
        open={create || !!selected}
        onOpenChange={(open) => {
          if (!open && guard.canLeave()) {
            setCreate(false);
            setSelected("");
          }
        }}
      >
        <SheetContent
          side="right"
          className="w-full min-w-0 gap-0 overflow-y-auto p-0 sm:max-w-4xl"
        >
          <SheetHeader className="sticky top-0 z-10 border-b bg-background/95 p-6 pr-14 backdrop-blur">
            <SheetTitle className="flex items-center gap-2">
              {kind === "skills" ? (
                <Layers3 className="size-5 text-primary" aria-hidden="true" />
              ) : (
                <BookOpen className="size-5 text-primary" aria-hidden="true" />
              )}
              {create
                ? kind === "skills"
                  ? "新建 Skill"
                  : "人工录入候选"
                : kind === "entries"
                  ? "知识详情"
                  : kind === "skills"
                    ? "Skill 详情"
                    : "候选详情"}
            </SheetTitle>
            <SheetDescription>
              版本、来源与审核操作在此展开；关闭前会确认尚未保存的输入。
            </SheetDescription>
          </SheetHeader>
          <div className="min-w-0 p-5 sm:p-8">
            {create &&
              (kind === "skills" ? (
                <SkillForm prefix={prefix} close={() => setCreate(false)} />
              ) : (
                <NewCandidate
                  prefix={prefix}
                  root={root}
                  close={(id) => {
                    setCreate(false);
                    setSelected(id);
                  }}
                />
              ))}
            {selected &&
              (kind === "entries" ? (
                <EntryDetail
                  key={selected}
                  id={selected}
                  prefix={prefix}
                  root={root}
                  organization={organization}
                />
              ) : kind === "skills" ? (
                <SkillDetail key={selected} id={selected} prefix={prefix} />
              ) : (
                <CandidateDetail
                  key={selected}
                  id={selected}
                  prefix={prefix}
                  organization={organization}
                />
              ))}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
function SourceChoice({
  root,
  value,
  onChange,
}: {
  root: string;
  value: KnowledgeSource[];
  onChange: (s: KnowledgeSource[]) => void;
}) {
  const [group, setGroup] = useState(""),
    [before, setBefore] = useState(0),
    groups = useInfiniteQuery({
      queryKey: [root, "source-groups"],
      initialPageParam: 0,
      queryFn: ({ pageParam, signal }) =>
        api<Group[]>(`${root}/groups?offset=${pageParam}&limit=50`, { signal }),
      getNextPageParam: (last, pages) =>
        last.length === 50 ? pages.length * 50 : undefined,
    }),
    messages = useQuery({
      queryKey: [root, "source-messages", group, before],
      enabled: !!group,
      queryFn: ({ signal }) =>
        api<GroupMessage[]>(
          `${root}/groups/${group}/messages?limit=50&before=${before}`,
          { signal },
        ),
    });
  return (
    <fieldset className="space-y-2">
      <legend>真实证据消息（先选群）</legend>
      <select
        aria-label="证据群"
        className={field}
        value={group}
        onChange={(e) => {
          setGroup(e.target.value);
          setBefore(0);
        }}
      >
        <option value="">请选择</option>
        {groups.data?.pages.flat().map((g) => (
          <option key={g.id} value={g.id}>
            {g.name}
          </option>
        ))}
      </select>
      {groups.hasNextPage && (
        <button type="button" onClick={() => groups.fetchNextPage()}>
          加载更多来源群
        </button>
      )}
      <ReadState query={messages} />
      {!messages.error &&
        messages.data?.map((m) => (
          <button
            type="button"
            className={button}
            key={m.id}
            aria-pressed={value.some((s) => s.message_ids.includes(m.id))}
            onClick={() =>
              onChange([
                {
                  group_id: group,
                  message_ids: [m.id],
                  references: m.references,
                },
              ])
            }
          >
            选择消息 #{m.sequence}：{m.body.slice(0, 150)}
          </button>
        ))}
      {(messages.data?.length || 0) === 50 && (
        <button
          type="button"
          className={button}
          onClick={() =>
            setBefore(Math.min(...messages.data!.map((m) => m.sequence)))
          }
        >
          更早的证据消息
        </button>
      )}
      <Sources values={value} />
    </fieldset>
  );
}
function NewCandidate({
  prefix,
  root,
  close,
}: {
  prefix: string;
  root: string;
  close: (id: string) => void;
}) {
  const [domain, setDomain] = useState(""),
    [knowledge, setKnowledge] = useState(""),
    [skill, setSkill] = useState(""),
    [change, setChange] = useState("new"),
    [reason, setReason] = useState("人工录入，等待审核"),
    [content, setContent] = useState<KnowledgeContent>(
      structuredClone(emptyKnowledgeContent),
    ),
    [instruction, setInstruction] = useState(""),
    [sources, setSources] = useState<KnowledgeSource[]>([]),
    action = useAction(prefix),
    guard = useDirty(true, "new-candidate");
  return (
    <form
      className="border p-4 space-y-3"
      onSubmit={async (e) => {
        e.preventDefault();
        await action.run<KnowledgeCandidate>(
          "/candidates",
          {
            domain_id: domain,
            knowledge_id: knowledge,
            skill_id: skill,
            change,
            reason,
            content,
            skill_instruction: instruction,
            sources,
          },
          (v) => {
            guard.setDirty(false, "new-candidate");
            close(v.id);
          },
        );
      }}
    >
      <h2>人工录入候选（不是模型提炼）</h2>
      <Picker
        prefix={prefix}
        path="domains"
        label="候选领域"
        value={domain}
        onChange={(v) => {
          setDomain(v);
          setKnowledge("");
          setSkill("");
        }}
      />
      <Picker
        prefix={prefix}
        path="entries"
        domain={domain}
        label="目标知识"
        value={knowledge}
        onChange={setKnowledge}
      />
      <Picker
        prefix={prefix}
        path="skills"
        domain={domain}
        label="目标 Skill"
        value={skill}
        onChange={setSkill}
      />
      <label>
        变化类型
        <select
          className={field}
          value={change}
          onChange={(e) => setChange(e.target.value)}
        >
          {[
            "new",
            "supplement",
            "correction",
            "duplicate",
            "conflict",
            "unknown",
          ].map((v) => (
            <option key={v}>{v}</option>
          ))}
        </select>
      </label>
      <label>
        匹配或变更说明
        <textarea
          className={field}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <ContentFields value={content} onChange={setContent} />
      <label>
        拟定 Skill 指令
        <textarea
          className={field}
          value={instruction}
          onChange={(e) => setInstruction(e.target.value)}
        />
      </label>
      <SourceChoice root={root} value={sources} onChange={setSources} />
      <Notice action={action} />
      <button
        className={button}
        disabled={action.busy || !domain || !sources.length}
      >
        提交人工候选
      </button>
      <button
        type="button"
        className={button}
        onClick={() => {
          if (guard.canLeave()) close("");
        }}
      >
        取消录入
      </button>
    </form>
  );
}
function CandidateDetail({
  prefix,
  id,
  organization,
}: {
  prefix: string;
  id: string;
  organization: string;
}) {
  const q = useQuery({
      queryKey: [prefix, "candidate", id],
      queryFn: ({ signal }) =>
        api<KnowledgeCandidate>(`${prefix}/candidates/${id}`, { signal }),
      refetchInterval: 5000,
    }),
    [edit, setEdit] = useState<KnowledgeCandidate | null>(null),
    [recheck, setRecheck] = useState(false),
    [recheckVersion, setRecheckVersion] = useState(0),
    [domain, setDomain] = useState(""),
    [target, setTarget] = useState(""),
    [skill, setSkill] = useState(""),
    [reason, setReason] = useState(""),
    action = useAction(prefix),
    guard = useDirty(!!edit || recheck || !!reason, "candidate-detail");
  if (q.error || !q.data) return <ReadState query={q} />;
  const v = q.data;
  return (
    <article className="space-y-6">
      <h2 className="text-lg font-semibold">
        候选详情 · v{v.version} · {statusName(v.status)}
      </h2>
      <p>
        {v.change}：{v.reason} {v.review_reason}
      </p>
      <p>
        基础：领域 v{v.base.domain}、知识 v{v.base.knowledge}、文档 v
        {v.base.document}、Skill v{v.base.skill}
      </p>
      {v.knowledge_applied && (
        <p>
          知识已应用至 {v.applied.knowledge_id} · v{v.applied.knowledge}
          ；剩余审核不会重复写入。
        </p>
      )}
      <Content value={v.content} organization={organization} />
      {v.skill_instruction && (
        <details className="rounded-lg border bg-muted/20 p-4">
          <summary className="cursor-pointer text-sm font-medium">
            拟议 Skill 指令
          </summary>
          <pre className="mt-4 max-h-80 overflow-auto whitespace-pre-wrap break-words text-sm leading-7">
            {v.skill_instruction}
          </pre>
        </details>
      )}
      <Sources values={v.sources} />
      {v.status === "pending" && (
        <>
          <div className="flex flex-wrap gap-2">
            <button
              className={button}
              disabled={action.busy || !!edit || recheck}
              onClick={() =>
                action.run(`/candidates/${id}/approve`, {
                  expected_version: v.version,
                  with_skill: false,
                })
              }
            >
              仅应用知识，Skill 待审
            </button>
            <button
              className={button}
              disabled={action.busy || !!edit || recheck}
              onClick={() =>
                action.run(`/candidates/${id}/approve`, {
                  expected_version: v.version,
                  with_skill: true,
                })
              }
            >
              审核知识与 Skill
            </button>
            <button
              className={button}
              onClick={() => {
                if (guard.canLeave()) {
                  setEdit(v);
                  setRecheck(false);
                }
              }}
            >
              修改候选
            </button>
            <button
              className={button}
              onClick={() => {
                if (guard.canLeave()) {
                  setRecheck(true);
                  setRecheckVersion(v.version);
                  setEdit(null);
                  setDomain(v.domain_id);
                  setTarget(v.base.knowledge_id);
                  setSkill(v.base.skill_id);
                }
              }}
            >
              重定位或重新核对
            </button>
          </div>
          {edit && (
            <CandidateEditor
              prefix={prefix}
              value={edit}
              close={() => setEdit(null)}
            />
          )}{" "}
          {recheck && (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                await action.run(
                  `/candidates/${id}/recheck`,
                  {
                    expected_version: recheckVersion,
                    domain_id: domain,
                    knowledge_id: target,
                    skill_id: skill,
                  },
                  () => setRecheck(false),
                );
              }}
              className="space-y-2 border p-3"
            >
              <Picker
                prefix={prefix}
                path="domains"
                label="重新定位领域"
                value={domain}
                onChange={setDomain}
              />
              <Picker
                prefix={prefix}
                path="entries"
                label="重新核对知识"
                domain={domain}
                value={target}
                onChange={setTarget}
              />
              <Picker
                prefix={prefix}
                path="skills"
                label="重新核对 Skill"
                domain={domain}
                value={skill}
                onChange={setSkill}
              />
              <button className={button} disabled={action.busy}>
                确认重新核对
              </button>
              <button
                type="button"
                className={button}
                onClick={() => {
                  if (guard.canLeave()) setRecheck(false);
                }}
              >
                取消重新核对
              </button>
            </form>
          )}
          <label className="block">
            驳回理由
            <textarea
              className={field}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button
            className={button}
            disabled={action.busy || !reason.trim() || !!edit || recheck}
            onClick={() =>
              action.run(
                `/candidates/${id}/reject`,
                { expected_version: v.version, reason },
                () => setReason(""),
              )
            }
          >
            驳回候选或剩余 Skill
          </button>
        </>
      )}
      <Notice action={action} />
      <button
        className={button}
        onClick={() => {
          if (guard.canLeave()) {
            setEdit(null);
            setRecheck(false);
            setReason("");
            action.clear();
            q.refetch();
          }
        }}
      >
        丢弃本地并重新读取候选
      </button>
    </article>
  );
}
function CandidateEditor({
  prefix,
  value,
  close,
}: {
  prefix: string;
  value: KnowledgeCandidate;
  close: () => void;
}) {
  const [content, setContent] = useState(structuredClone(value.content)),
    [instruction, setInstruction] = useState(value.skill_instruction),
    action = useAction(prefix);
  return (
    <form
      className="space-y-3 border p-3"
      onSubmit={async (e) => {
        e.preventDefault();
        await action.run(
          `/candidates/${value.id}`,
          {
            expected_version: value.version,
            content: value.knowledge_applied ? undefined : content,
            skill_instruction: instruction,
          },
          close,
          "PATCH",
        );
      }}
    >
      <h3>本地候选修改 · 基础 v{value.version}</h3>
      {!value.knowledge_applied && (
        <ContentFields value={content} onChange={setContent} />
      )}
      <label>
        Skill 指令
        <textarea
          aria-label="Skill 指令"
          className={field}
          value={instruction}
          onChange={(e) => setInstruction(e.target.value)}
        />
      </label>
      <Notice action={action} />
      <button className={button} disabled={action.busy}>
        保存候选修改
      </button>
    </form>
  );
}
function EntryDetail({
  prefix,
  root,
  id,
  organization,
}: {
  prefix: string;
  root: string;
  id: string;
  organization: string;
}) {
  const q = useQuery({
      queryKey: [prefix, "entry", id],
      queryFn: ({ signal }) =>
        api<KnowledgeEntry>(`${prefix}/entries/${id}`, { signal }),
      refetchInterval: 5000,
    }),
    [offset, setOffset] = useState(0),
    history = useQuery({
      queryKey: [prefix, "versions", id, offset],
      queryFn: ({ signal }) =>
        api<KnowledgeVersion[]>(
          `${prefix}/entries/${id}/versions?offset=${offset}&limit=50`,
          { signal },
        ),
    }),
    feedback = useQuery({
      queryKey: [prefix, "feedback", id],
      queryFn: ({ signal }) =>
        api<KnowledgeFeedback[]>(`${prefix}/entries/${id}/feedback?limit=50`, {
          signal,
        }),
    }),
    [reason, setReason] = useState(""),
    [restore, setRestore] = useState(0),
    [restoreVersion, setRestoreVersion] = useState(0),
    [restoreBase, setRestoreBase] = useState<Article | null>(null),
    [restoreLoading, setRestoreLoading] = useState(false),
    [restoreError, setRestoreError] = useState(""),
    restoreController = useRef<AbortController | null>(null),
    [confirm, setConfirm] = useState(false),
    action = useAction(prefix),
    guard = useDirty(!!reason || !!restore, "knowledge-entry");
  useEffect(() => () => restoreController.current?.abort(), []);
  if (q.error || !q.data) return <ReadState query={q} />;
  const v = q.data;
  async function selectRestore(revision: number) {
    if (!guard.canLeave()) return;
    restoreController.current?.abort();
    const controller = new AbortController();
    restoreController.current = controller;
    setRestore(revision);
    setRestoreVersion(v.version);
    setRestoreBase(null);
    setConfirm(false);
    setRestoreError("");
    setRestoreLoading(true);
    try {
      const doc = await api<Article>(`${root}/articles/${v.document_id}`, {
        signal: controller.signal,
      });
      if (!controller.signal.aborted) setRestoreBase(doc);
    } catch (e) {
      if (!controller.signal.aborted) setRestoreError(message(e));
    } finally {
      if (!controller.signal.aborted) setRestoreLoading(false);
    }
  }
  async function restoreRevision() {
    const doc = restoreBase;
    if (!doc || restoreError) return;
    await action.run(
      `/entries/${id}/restore`,
      {
        expected_version: restoreVersion,
        revision: restore,
        expected_document_revision: doc.revision,
        expected_document_version: doc.version,
        confirm_independent_edit: confirm,
      },
      () => {
        setRestore(0);
        setConfirm(false);
      },
    );
  }
  return (
    <article className="border p-4 space-y-4">
      <h2>
        {v.title} · 知识 v{v.revision} / 元数据 v{v.version}
      </h2>
      <SafeLink href={`/workspace/documents/${v.document_id}`}>
        打开对应草稿文档（不会自动发布）
      </SafeLink>
      <Content value={v.content} organization={organization} />
      <Sources values={v.sources} />
      <div className="flex gap-2">
        <button
          className={button}
          disabled={action.busy}
          onClick={() =>
            action.run(`/entries/${id}/status`, {
              expected_version: v.version,
              status: v.status === "active" ? "disabled" : "active",
            })
          }
        >
          {v.status === "active" ? "停用知识" : "重新启用知识"}
        </button>
        <button
          className={button}
          disabled={action.busy}
          onClick={() =>
            action.run(`/entries/${id}/feedback`, {
              revision: v.revision,
              helpful: true,
            })
          }
        >
          有帮助（{v.helpful}）
        </button>
      </div>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          await action.run(
            `/entries/${id}/feedback`,
            { revision: v.revision, helpful: false, reason },
            () => setReason(""),
          );
        }}
      >
        <label>
          纠错反馈（只建待审候选）
          <textarea
            required
            className={field}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
        <button className={button} disabled={action.busy}>
          提交纠错反馈
        </button>
      </form>
      <details>
        <summary>知识历史与恢复</summary>
        <ReadState query={history} />
        {!history.error &&
          history.data?.map((h) => (
            <details key={h.version}>
              <summary>
                知识 v{h.version} · 文档 v{h.document_revision}
              </summary>
              <Content value={h.content} organization={organization} />
              <button
                className={button}
                onClick={() => selectRestore(h.version)}
              >
                选择恢复知识 v{h.version}
              </button>
            </details>
          ))}
        <Paging
          offset={offset}
          setOffset={setOffset}
          count={history.data?.length || 0}
        />
        {restore > 0 && (
          <div className="border p-3">
            <p>将历史 v{restore} 追加为新版本，不覆盖旧历史。</p>
            {restoreLoading && <p role="status">正在固定当前草稿版本…</p>}
            {restoreError && <p role="alert">{restoreError}</p>}
            {!restoreError && restoreBase && (
              <details>
                <summary>
                  核对当前草稿 v{restoreBase.revision} / CAS v
                  {restoreBase.version}
                </summary>
                <Markdown
                  source={restoreBase.body}
                  organizationID={organization}
                />
              </details>
            )}
            <label>
              <input
                type="checkbox"
                checked={confirm}
                onChange={(e) => setConfirm(e.target.checked)}
              />
              我已核对文档，确认替换独立编辑内容
            </label>
            <button
              className={button}
              disabled={
                action.busy || !restoreBase || !!restoreError || restoreLoading
              }
              onClick={() =>
                restoreRevision().catch((e) => window.alert(message(e)))
              }
            >
              确认追加恢复
            </button>
            <button
              className={button}
              onClick={() => {
                restoreController.current?.abort();
                setRestore(0);
              }}
            >
              取消恢复
            </button>
          </div>
        )}
      </details>
      <details>
        <summary>反馈记录（最近 50 条）</summary>
        <ReadState query={feedback} />
        {!feedback.error &&
          feedback.data?.map((f) => (
            <p key={f.id}>
              v{f.revision} · {f.helpful ? "有帮助" : f.reason}
              {f.candidate_id ? ` · 待审候选 ${f.candidate_id}` : ""}
            </p>
          ))}
      </details>
      <Notice action={action} />
    </article>
  );
}
function SkillForm({
  prefix,
  value,
  close,
}: {
  prefix: string;
  value?: KnowledgeSkill;
  close: () => void;
}) {
  const [domain, setDomain] = useState(value?.domain_id || ""),
    [name, setName] = useState(value?.name || ""),
    [description, setDescription] = useState(value?.description || ""),
    [instruction, setInstruction] = useState(value?.instruction || ""),
    [selected, setSelected] = useState(""),
    [pins, setPins] = useState(value?.knowledge || []),
    action = useAction(prefix),
    guard = useDirty(true, "skill-editor");
  return (
    <form
      className="space-y-3 border p-4"
      onSubmit={async (e) => {
        e.preventDefault();
        await action.run(
          `/skills${value ? `/${value.id}` : ""}`,
          {
            domain_id: domain,
            name,
            description,
            instruction,
            knowledge: pins,
            expected_version: value?.version || 0,
          },
          () => {
            guard.setDirty(false, "skill-editor");
            close();
          },
          value ? "PATCH" : "POST",
        );
      }}
    >
      <h2>{value ? "编辑 Skill" : "新建 Skill"}</h2>
      <Picker
        prefix={prefix}
        path="domains"
        label="Skill 领域"
        value={domain}
        onChange={setDomain}
      />
      <label className="block">
        Skill 名称
        <input
          required
          className={field}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label className="block">
        Skill 说明
        <textarea
          className={field}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </label>
      <label className="block">
        Skill 执行指令
        <textarea
          aria-label="Skill 执行指令"
          required
          className={field}
          value={instruction}
          onChange={(e) => setInstruction(e.target.value)}
        />
      </label>
      <Picker
        prefix={prefix}
        path="entries"
        domain={domain}
        label="选择固定知识"
        value={selected}
        onChange={setSelected}
      />
      <button
        type="button"
        className={button}
        disabled={!selected}
        onClick={async () => {
          try {
            const entry = await api<KnowledgeEntry>(
              `${prefix}/entries/${selected}`,
            );
            setPins([
              ...pins.filter((p) => p.id !== entry.id),
              { id: entry.id, version: entry.revision },
            ]);
            setSelected("");
          } catch (e) {
            window.alert(message(e));
          }
        }}
      >
        固定当前知识版本
      </button>
      {pins.map((p) => (
        <p key={p.id}>
          知识 {p.id} · v{p.version}
          <button
            type="button"
            className={button}
            onClick={() => setPins(pins.filter((v) => v.id !== p.id))}
          >
            移除固定引用 {p.id}
          </button>
        </p>
      ))}
      <p>Skill 不能扩大当前人类委托、目标或动作权限。</p>
      <Notice action={action} />
      <button className={button} disabled={action.busy}>
        保存 Skill
      </button>
      <button
        type="button"
        className={button}
        onClick={() => {
          if (guard.canLeave()) close();
        }}
      >
        取消 Skill 编辑
      </button>
    </form>
  );
}
function SkillDetail({ prefix, id }: { prefix: string; id: string }) {
  const q = useQuery({
      queryKey: [prefix, "skill", id],
      queryFn: ({ signal }) =>
        api<KnowledgeSkill>(`${prefix}/skills/${id}`, { signal }),
      refetchInterval: 5000,
    }),
    [offset, setOffset] = useState(0),
    history = useQuery({
      queryKey: [prefix, "skill-versions", id, offset],
      queryFn: ({ signal }) =>
        api<KnowledgeSkill[]>(
          `${prefix}/skills/${id}/versions?offset=${offset}&limit=50`,
          { signal },
        ),
    }),
    [edit, setEdit] = useState<KnowledgeSkill | null>(null),
    action = useAction(prefix),
    guard = useGuard();
  if (q.error || !q.data) return <ReadState query={q} />;
  const v = q.data;
  return (
    <article className="space-y-3 border p-4">
      <h2>
        {v.name} · 指令 v{v.revision} / 元数据 v{v.version}
        {v.builtin ? " · 内置只读" : ""}
      </h2>
      <p>{v.description}</p>
      <div className="rounded-xl border bg-muted/20 p-5">
        <p className="mb-3 text-xs font-medium text-muted-foreground">
          固定 Skill 指令
        </p>
        <pre className="max-h-96 overflow-auto whitespace-pre-wrap break-words text-sm leading-7">
          {v.instruction}
        </pre>
      </div>
      {v.knowledge.map((p) => (
        <p key={p.id}>
          固定知识 {p.id} · v{p.version}
        </p>
      ))}
      <Sources values={v.sources} />
      {!v.builtin && (
        <>
          <button
            className={button}
            onClick={() => {
              if (guard.canLeave()) setEdit(v);
            }}
          >
            编辑 Skill 指令
          </button>
          <button
            className={button}
            disabled={action.busy}
            onClick={() =>
              action.run(`/skills/${id}/status`, {
                expected_version: v.version,
                status: v.status === "active" ? "disabled" : "active",
              })
            }
          >
            {v.status === "active" ? "停用 Skill" : "重新启用 Skill"}
          </button>
          {edit && (
            <SkillForm
              prefix={prefix}
              value={edit}
              close={() => setEdit(null)}
            />
          )}
        </>
      )}
      <details>
        <summary>Skill 历史</summary>
        <ReadState query={history} />
        {!history.error &&
          history.data?.map((h) => (
            <details key={h.revision}>
              <summary>指令 v{h.revision}</summary>
              <pre className="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-muted/30 p-4 text-sm leading-7">
                {h.instruction}
              </pre>
              {!v.builtin && (
                <button
                  className={button}
                  disabled={action.busy || !!edit}
                  onClick={() => {
                    if (
                      window.confirm("将历史指令及固定知识引用追加为新版本？")
                    )
                      action.run(`/skills/${id}/restore`, {
                        expected_version: v.version,
                        revision: h.revision,
                      });
                  }}
                >
                  恢复 Skill v{h.revision} 为新版本
                </button>
              )}
            </details>
          ))}
        <Paging
          offset={offset}
          setOffset={setOffset}
          count={history.data?.length || 0}
        />
      </details>
      <Notice action={action} />
    </article>
  );
}
