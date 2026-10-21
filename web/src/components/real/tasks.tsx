"use client";
import { useEffect, useState, type FormEvent } from "react";
import dynamic from "next/dynamic";
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type {
  AgentConfiguration,
  Article,
  Asset,
  Schedule,
  ScheduleTiming,
  ScheduleTrigger,
  TaskArtifact,
  TaskRecord,
  TaskRequest,
  TaskMessageSource,
  TaskRun,
} from "@/lib/api/types";
import { SafeLink, useGuard } from "../providers";
import { Button } from "../ui/button";
import { Badge } from "../ui/badge";
import { Card, CardHeader, CardContent, CardFooter } from "../ui/card";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../ui/sheet";
import { Markdown } from "../markdown";
import {
  CalendarClock,
  FileText,
  ListTodo,
  Layers3,
  ArrowLeft,
} from "lucide-react";
const Diff = dynamic(() => import("../merge-view"), { ssr: false });
const input = "mt-1 w-full rounded border bg-background p-2";
const statuses = [
  "queued",
  "running",
  "succeeded",
  "failed",
  "cancelled",
  "conflicted",
  "blocked",
];
const labels: Record<string, string> = {
  queued: "排队",
  running: "执行中",
  succeeded: "成功",
  failed: "失败",
  cancelled: "取消",
  conflicted: "冲突",
  blocked: "权限或配置失效",
};
const active = (status?: string) => status === "queued" || status === "running";
function date(value: string) {
  return new Date(value).getUTCFullYear() > 1
    ? new Intl.DateTimeFormat("zh-CN", {
        timeZone: "Asia/Shanghai",
        dateStyle: "short",
        timeStyle: "medium",
      }).format(new Date(value))
    : "—";
}
export function Tasks({ source }: { source?: TaskMessageSource }) {
  const { organization } = useOrganization(),
    [tab, setTab] = useState("list"),
    [search, setSearch] = useState(""),
    [filter, setFilter] = useState(""),
    [form, setForm] = useState<"task" | "schedule" | null>(
      source ? "task" : null,
    ),
    [offset, setOffset] = useState(0),
    guard = useGuard(),
    client = useQueryClient();
  const q = useQuery({
    queryKey: ["tasks", organization?.id, search, filter, offset],
    enabled: !!organization,
    queryFn: ({ signal }) =>
      api<TaskRecord[]>(
        organizationPath(organization!.id) +
          `/tasks?${new URLSearchParams({ q: search, status: filter, offset: String(offset), limit: "50" })}`,
        { signal },
      ),
    refetchInterval: 2000,
  });
  if (!organization) return <p>请登录并加入组织。</p>;
  const rows = q.error ? [] : (q.data ?? []);
  function edit(kind: "task" | "schedule" | null) {
    if (!guard.canLeave()) return;
    setForm(kind);
  }
  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold">任务与计划</h1>
          <p className="text-sm text-muted-foreground">
            真实后台执行；关闭浏览器不取消任务。时间均为 Asia/Shanghai。
          </p>
        </div>
        <div className="flex gap-2">
          <Button onClick={() => edit("task")}>
            <ListTodo aria-hidden="true" />
            新建任务
          </Button>
          <Button variant="outline" onClick={() => edit("schedule")}>
            <CalendarClock aria-hidden="true" />
            新建计划
          </Button>
        </div>
      </header>
      <Sheet
        open={!!form}
        onOpenChange={(open) => {
          if (!open) edit(null);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
          <SheetHeader className="px-6 pt-6">
            <SheetTitle>
              {form === "schedule" ? "新建时间计划" : "新建任务"}
            </SheetTitle>
            <SheetDescription>
              明确目标、动作与参数。只提交原有真实委托，不自动扩大权限。
            </SheetDescription>
          </SheetHeader>
          {form && (
            <TaskForm
              key={form}
              organization={organization.id}
              source={source}
              schedule={form === "schedule"}
              close={() => edit(null)}
              saved={() => {
                setForm(null);
                client.invalidateQueries({ queryKey: ["tasks"] });
                client.invalidateQueries({ queryKey: ["schedules"] });
              }}
            />
          )}
        </SheetContent>
      </Sheet>
      <nav aria-label="任务视图" className="flex flex-wrap gap-2 border-b pb-3">
        {[
          ["list", "列表"],
          ["board", "看板"],
          ["schedules", "时间计划"],
        ].map(([id, label]) => (
          <Button
            key={id}
            variant={tab === id ? "secondary" : "ghost"}
            aria-pressed={tab === id}
            onClick={() => setTab(id)}
          >
            {label}
          </Button>
        ))}
      </nav>
      {tab === "schedules" ? (
        <Schedules organization={organization.id} />
      ) : (
        <>
          <Card>
            <CardContent className="flex flex-wrap gap-4">
              <label>
                搜索任务
                <input
                  className={input}
                  value={search}
                  maxLength={200}
                  onChange={(e) => {
                    setSearch(e.target.value);
                    setOffset(0);
                  }}
                />
              </label>
              <label>
                执行状态
                <select
                  className={input}
                  value={filter}
                  onChange={(e) => {
                    setFilter(e.target.value);
                    setOffset(0);
                  }}
                >
                  <option value="">全部</option>
                  {statuses.map((s) => (
                    <option key={s} value={s}>
                      {labels[s]}
                    </option>
                  ))}
                </select>
              </label>
            </CardContent>
          </Card>
          {q.error && <p role="alert">{message(q.error)}</p>}
          {q.isPending ? (
            <p
              role="status"
              className="rounded-xl border border-dashed p-10 text-center text-muted-foreground"
            >
              正在读取真实任务…
            </p>
          ) : rows.length === 0 ? (
            <div className="rounded-xl border border-dashed p-12 text-center">
              <ListTodo
                className="mx-auto mb-4 size-7 text-muted-foreground"
                aria-hidden="true"
              />
              <p>没有当前可读任务。</p>
              <p className="mt-2 text-sm text-muted-foreground">
                创建任务前，请先明确目标与允许的动作。
              </p>
            </div>
          ) : tab === "board" ? (
            <div className="grid gap-3 md:grid-cols-3">
              {statuses.map((status) => (
                <section
                  className="min-w-0 space-y-4 rounded-md border bg-muted/20 p-4"
                  key={status}
                >
                  <h2 className="font-semibold">
                    {labels[status]} · 当前页{" "}
                    {rows.filter((t) => t.latest?.status === status).length}
                  </h2>
                  {rows
                    .filter((t) => t.latest?.status === status)
                    .map((t) => (
                      <TaskCard key={t.id} task={t} />
                    ))}
                </section>
              ))}
            </div>
          ) : (
            <div className="space-y-2">
              {rows.map((t) => (
                <TaskCard key={t.id} task={t} />
              ))}
            </div>
          )}
          <div className="flex gap-3">
            <Button
              disabled={offset === 0}
              onClick={() => setOffset((v) => Math.max(0, v - 50))}
            >
              上一页
            </Button>
            <span>第 {offset / 50 + 1} 页</span>
            <Button
              disabled={rows.length < 50}
              onClick={() => setOffset((v) => v + 50)}
            >
              下一页
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
function delegationLabel(d: TaskRecord["delegation"]) {
  const actions: Record<string, string> = {
    edit: "正文新建/编辑",
    metadata: "分类与标签",
    generate: "生成 TXT/Markdown",
    rename: "重命名",
    replace: "覆盖文件",
    public: "改为公开",
    private: "改为私有",
    delete: "删除",
  };
  const modes: Record<string, string> = {
    edit: "仅保存草稿",
    proposal: "仅提交提案",
    publish: "明确发布",
  };
  return `${d.kind === "document" ? "文档" : "附件"} · ${actions[d.action] ?? d.action}${d.mode ? ` · ${modes[d.mode] ?? d.mode}` : ""}`;
}
function RunStatus({ status }: { status?: string }) {
  return (
    <Badge
      variant="outline"
      className={
        status === "succeeded"
          ? "border-primary/20 bg-primary/5 text-primary"
          : status === "failed" ||
              status === "conflicted" ||
              status === "blocked"
            ? "border-destructive/20 text-destructive"
            : "text-muted-foreground"
      }
    >
      {labels[status ?? ""] ?? "等待计划触发"}
    </Badge>
  );
}
function TaskCard({ task: t }: { task: TaskRecord }) {
  return (
    <article className="min-w-0">
      <Card className="transition-colors hover:border-foreground/30">
        <CardHeader className="items-center">
          <SafeLink
            className="min-w-0 break-words font-semibold text-foreground underline-offset-4 hover:underline"
            href={`/workspace/ai/tasks/${t.id}`}
          >
            {t.title}
          </SafeLink>
          <RunStatus status={t.latest?.status} />
        </CardHeader>
        <CardContent>
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            {t.delegation.kind === "document" ? (
              <FileText className="size-4 shrink-0" aria-hidden="true" />
            ) : (
              <Layers3 className="size-4 shrink-0" aria-hidden="true" />
            )}
            {delegationLabel(t.delegation)}
          </p>
        </CardContent>
        <CardFooter>
          <p className="text-xs leading-6 text-muted-foreground">
            创建于 {date(t.created_at)} · 已执行 {t.latest?.number ?? 0} 次 ·{" "}
            {t.delegation.targets?.length
              ? `${t.delegation.targets.length} 个明确目标`
              : "新建产物"}
          </p>
        </CardFooter>
      </Card>
    </article>
  );
}
function Resources({
  organization,
  kind,
  label,
  values,
  onChange,
  single = false,
}: {
  organization: string;
  kind: "document" | "attachment";
  label: string;
  values: string[];
  onChange: (ids: string[]) => void;
  single?: boolean;
}) {
  const [search, setSearch] = useState(""),
    q = useInfiniteQuery({
      queryKey: ["task-resources", organization, kind, search],
      initialPageParam: 0,
      queryFn: ({ signal, pageParam }) =>
        api<(Article | Asset)[]>(
          organizationPath(organization) +
            `/${kind === "document" ? "articles" : "files"}?${new URLSearchParams({ q: search, offset: String(pageParam), limit: "50" })}`,
          { signal },
        ),
      getNextPageParam: (last, pages) =>
        last.length === 50 ? pages.length * 50 : undefined,
    });
  return (
    <fieldset className="space-y-2 rounded border p-3">
      <legend>{label}</legend>
      <label className="block text-sm">
        筛选{label}
        <input
          className={input}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </label>
      <p className="text-xs text-muted-foreground">
        已选 {values.length} 项；这是
        {label.includes("目标") ? "明确写入目标" : "只读引用，不授予写权限"}。
      </p>
      {q.error && <p role="alert">{message(q.error)}</p>}
      <div className="max-h-48 overflow-y-auto">
        {q.data?.pages.flat().map((r) => (
          <label key={r.id} className="flex items-start gap-2 py-1">
            <input
              type="checkbox"
              checked={values.includes(r.id)}
              onChange={(e) =>
                onChange(
                  e.target.checked
                    ? single
                      ? [r.id]
                      : [...values, r.id]
                    : values.filter((id) => id !== r.id),
                )
              }
            />
            <span>
              {"title" in r ? r.title : r.name}
              <small className="block text-muted-foreground">{r.id}</small>
            </span>
          </label>
        ))}
      </div>
      {q.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          disabled={q.isFetchingNextPage}
          onClick={() => q.fetchNextPage()}
        >
          读取更多资源
        </Button>
      )}
    </fieldset>
  );
}
function TaskForm({
  source,
  organization,
  schedule,
  close,
  saved,
}: {
  source?: TaskMessageSource;
  organization: string;
  schedule: boolean;
  close: () => void;
  saved: () => void;
}) {
  const [title, setTitle] = useState(""),
    [instruction, setInstruction] = useState(""),
    [agent, setAgent] = useState(""),
    [kind, setKind] = useState<"document" | "attachment">("document"),
    [action, setAction] = useState("edit"),
    [mode, setMode] = useState("edit"),
    [targets, setTargets] = useState<string[]>([]),
    [documents, setDocuments] = useState<string[]>([]),
    [assets, setAssets] = useState<string[]>([]),
    [replacement, setReplacement] = useState<string[]>([]),
    [publicConfirm, setPublicConfirm] = useState(false),
    [publishConfirm, setPublishConfirm] = useState(false),
    [timing, setTiming] = useState<ScheduleTiming>({
      kind: "once",
      clock: "09:00",
      at: "",
      weekday: 1,
    }),
    [once, setOnce] = useState(""),
    [dirty, setDirty] = useState(false),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    guard = useGuard();
  const agents = useInfiniteQuery({
    queryKey: ["agents", organization],
    initialPageParam: 0,
    queryFn: ({ signal, pageParam }) =>
      api<AgentConfiguration[]>(
        organizationPath(organization) + `/agents?offset=${pageParam}&limit=50`,
        { signal },
      ),
    getNextPageParam: (last, pages) =>
      last.length === 50 ? pages.length * 50 : undefined,
  });
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [guard, dirty]);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (kind === "document" && mode === "publish" && !publishConfirm) {
      setError("请明确确认发布授权。");
      return;
    }
    if (kind === "attachment" && action !== "generate" && !targets.length) {
      setError("请选择明确目标。");
      return;
    }
    setBusy(true);
    try {
      const request: TaskRequest = {
        message_source: source,
        title,
        instruction,
        agent_id: agent,
        delegation: {
          kind,
          action,
          mode: kind === "document" ? mode : "",
          targets,
          document_references: documents,
          asset_references: assets,
          replacement_asset_id: replacement[0] ?? "",
          allow_public_replacement: publicConfirm,
        },
      };
      if (schedule) {
        let at = "0001-01-01T00:00:00Z";
        if (timing.kind === "once") {
          const d = new Date(once + ":00+08:00");
          if (
            !once ||
            !Number.isFinite(d.getTime()) ||
            d.getTime() <= Date.now()
          )
            throw new Error("一次计划必须是未来的上海时间。");
          at = d.toISOString();
        }
        await api(organizationPath(organization) + "/schedules", {
          method: "POST",
          body: { task: request, timing: { ...timing, at } },
        });
      } else
        await api(organizationPath(organization) + "/tasks", {
          method: "POST",
          body: request,
        });
      guard.setDirty(false);
      setDirty(false);
      saved();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  function changeKind(value: "document" | "attachment") {
    setKind(value);
    setAction(value === "document" ? "edit" : "generate");
    setMode("edit");
    setTargets([]);
    setReplacement([]);
    setPublicConfirm(false);
    setPublishConfirm(false);
  }
  return (
    <form
      className="space-y-6 px-6 pb-8"
      onSubmit={submit}
      onChange={() => setDirty(true)}
    >
      <h2 className="font-semibold">1. 任务信息</h2>
      {source && (
        <p role="note" className="rounded border p-3">
          来源群消息：{source.group_id} / {source.message_id}
          。服务器将固定消息及引用版本；请明确选择
          Agent、目标和动作。来源群权限会持续生效，生成结果不能借此公开。
        </p>
      )}
      <label className="block">
        任务标题
        <input
          required
          maxLength={200}
          className={input}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
        />
      </label>
      <label className="block">
        执行 Agent
        <select
          required
          className={input}
          value={agent}
          onChange={(e) => setAgent(e.target.value)}
        >
          <option value="">请选择已启用的 Agent</option>
          {agents.data?.pages
            .flat()
            .filter((a) => a.enabled)
            .map((a) => (
              <option key={a.id} value={a.id}>
                {a.name} · {a.model}
              </option>
            ))}
        </select>
      </label>
      {agents.error && <p role="alert">{message(agents.error)}</p>}
      {agents.hasNextPage && (
        <Button type="button" onClick={() => agents.fetchNextPage()}>
          更多 Agent
        </Button>
      )}
      <div className="space-y-4 border-t pt-6">
        <h2 className="font-semibold">2. 写入目标与委托动作</h2>
        <div className="grid gap-4 md:grid-cols-3">
          <label>
            目标类型
            <select
              className={input}
              value={kind}
              onChange={(e) => changeKind(e.target.value as typeof kind)}
            >
              <option value="document">文档</option>
              <option value="attachment">文件</option>
            </select>
          </label>
          <div className="space-y-3 md:col-span-3">
            {kind === "attachment" && action === "generate" ? (
              <p className="text-sm text-muted-foreground">
                生成真实 UTF-8 TXT/Markdown，不执行代码或生成伪二进制文件。
              </p>
            ) : (
              <Resources
                organization={organization}
                kind={kind}
                label="写入目标"
                values={targets}
                onChange={setTargets}
              />
            )}
            <p className="text-xs leading-6 text-muted-foreground">
              正文编辑未选目标时仅允许新建一篇草稿；分类标签与提案必须选择现有文档。一次执行只提交每个目标的一个新版本。
            </p>
          </div>
          <label>
            委托动作
            <select
              className={input}
              value={action}
              onChange={(e) => {
                setAction(e.target.value);
                setTargets([]);
                setReplacement([]);
                setMode("edit");
                setPublicConfirm(false);
              }}
            >
              {(kind === "document"
                ? [
                    ["edit", "正文新建/编辑"],
                    ["metadata", "分类与标签"],
                  ]
                : [
                    ["generate", "生成 TXT/Markdown"],
                    ["rename", "重命名"],
                    ["replace", "用已选文件覆盖"],
                    ["public", "改为公开"],
                    ["private", "改为私有"],
                    ["delete", "删除"],
                  ]
              ).map(([id, label]) => (
                <option value={id} key={id}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          {kind === "document" && action === "edit" && (
            <label>
              提交方式
              <select
                className={input}
                value={mode}
                onChange={(e) => {
                  setMode(e.target.value);
                  setPublishConfirm(false);
                }}
              >
                <option value="edit">只保存草稿</option>
                <option value="proposal">只提交提案</option>
                <option value="publish">保存并明确发布</option>
              </select>
            </label>
          )}
        </div>
        {kind === "document" && mode === "publish" && (
          <label className="flex gap-2">
            <input
              type="checkbox"
              checked={publishConfirm}
              onChange={(e) => setPublishConfirm(e.target.checked)}
            />
            我明确授权将本次保存的版本发布到公开站点
          </label>
        )}
        {kind === "attachment" && action === "replace" && (
          <>
            <Resources
              organization={organization}
              kind="attachment"
              label="覆盖来源文件"
              single
              values={replacement}
              onChange={setReplacement}
            />
            <label className="flex gap-2">
              <input
                type="checkbox"
                checked={publicConfirm}
                onChange={(e) => setPublicConfirm(e.target.checked)}
              />
              确认公开文件的同 ID 覆盖会影响全部引用
            </label>
          </>
        )}
      </div>
      <details className="rounded-xl border bg-muted/20 p-4">
        <summary className="cursor-pointer font-medium">
          添加只读资源引用
        </summary>
        <div className="grid gap-3 py-3 md:grid-cols-2">
          <Resources
            organization={organization}
            kind="document"
            label="文档引用"
            values={documents}
            onChange={setDocuments}
          />
          <Resources
            organization={organization}
            kind="attachment"
            label="文件引用"
            values={assets}
            onChange={setAssets}
          />
        </div>
      </details>
      <section className="space-y-4 border-t pt-6">
        <h2 className="font-semibold">3. 指令与参数</h2>
        <label className="block">
          明确执行指令
          <textarea
            aria-label="明确执行指令"
            required
            maxLength={8000}
            rows={5}
            className={input}
            value={instruction}
            onChange={(e) => setInstruction(e.target.value)}
          />
        </label>
        <p className="text-xs leading-6 text-muted-foreground">
          自然语言不会增加写授权，执行仍受上方明确目标与动作约束。
        </p>
      </section>
      {schedule && (
        <fieldset className="grid gap-4 rounded-xl border bg-muted/20 p-5 md:grid-cols-3">
          <legend>计划时间 · Asia/Shanghai</legend>
          <label>
            重复规则
            <select
              className={input}
              value={timing.kind}
              onChange={(e) =>
                setTiming({
                  ...timing,
                  kind: e.target.value as ScheduleTiming["kind"],
                })
              }
            >
              <option value="once">一次</option>
              <option value="daily">每日</option>
              <option value="weekly">每周</option>
            </select>
          </label>
          {timing.kind === "once" ? (
            <label>
              上海日期时间
              <input
                required
                type="datetime-local"
                className={input}
                value={once}
                onChange={(e) => setOnce(e.target.value)}
              />
            </label>
          ) : (
            <label>
              上海时刻
              <input
                required
                type="time"
                className={input}
                value={timing.clock}
                onChange={(e) =>
                  setTiming({ ...timing, clock: e.target.value })
                }
              />
            </label>
          )}
          {timing.kind === "weekly" && (
            <label>
              星期
              <select
                className={input}
                value={timing.weekday}
                onChange={(e) =>
                  setTiming({ ...timing, weekday: Number(e.target.value) })
                }
              >
                {["日", "一", "二", "三", "四", "五", "六"].map((day, i) => (
                  <option value={i} key={i}>
                    星期{day}
                  </option>
                ))}
              </select>
            </label>
          )}
          <p className="text-sm md:col-span-3">
            不补跑离线期间全部时点，同计划上次未结束则跳过。暂停不取消已接纳的执行。
          </p>
        </fieldset>
      )}
      {error && <p role="alert">{error}</p>}
      <div className="sticky bottom-0 flex flex-wrap gap-3 border-t bg-card py-4">
        <Button type="submit" disabled={busy}>
          {busy ? "提交中…" : schedule ? "保存计划" : "提交任务"}
        </Button>
        <Button type="button" variant="outline" disabled={busy} onClick={close}>
          关闭新建表单
        </Button>
      </div>
    </form>
  );
}
function Schedules({ organization }: { organization: string }) {
  const [offset, setOffset] = useState(0),
    [selected, setSelected] = useState<string | null>(null),
    [triggerOffset, setTriggerOffset] = useState(0),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    client = useQueryClient();
  const prefix = organizationPath(organization),
    q = useQuery({
      queryKey: ["schedules", organization, offset],
      queryFn: ({ signal }) =>
        api<Schedule[]>(prefix + `/schedules?offset=${offset}&limit=50`, {
          signal,
        }),
      refetchInterval: 5000,
    }),
    history = useQuery({
      queryKey: ["schedule-triggers", organization, selected, triggerOffset],
      enabled: !!selected,
      queryFn: ({ signal }) =>
        api<ScheduleTrigger[]>(
          prefix +
            `/schedules/${selected}/triggers?offset=${triggerOffset}&limit=50`,
          { signal },
        ),
      refetchInterval: 5000,
    });
  async function mutate(s: Schedule) {
    setBusy(true);
    setError("");
    try {
      await api(prefix + `/schedules/${s.id}`, {
        method: "PATCH",
        body: {
          action: s.status === "paused" ? "resume" : "pause",
          expected_version: s.version,
        },
      });
      await client.invalidateQueries({ queryKey: ["schedules", organization] });
    } catch (e) {
      setError(message(e));
      await client.invalidateQueries({ queryKey: ["schedules", organization] });
    } finally {
      setBusy(false);
    }
  }
  const rows = q.error ? [] : (q.data ?? []);
  return (
    <section className="space-y-5">
      <div className="space-y-2">
        <h2 className="text-lg font-semibold">持久时间计划</h2>
        <p className="text-sm leading-7 text-muted-foreground">
          上海时区触发；关闭浏览器不影响后台计划。暂停只阻止新的接纳，不取消已开始的执行。
        </p>
      </div>
      {(error || q.error) && <p role="alert">{error || message(q.error)}</p>}
      {q.isPending ? (
        <p>读取中…</p>
      ) : rows.length === 0 ? (
        <p>尚无当前可读计划。</p>
      ) : (
        rows.map((s) => (
          <article
            className="space-y-4 rounded-lg border bg-card p-6"
            key={s.id}
          >
            <h3 className="font-semibold">{s.title}</h3>
            <p>
              {s.status === "paused"
                ? "已暂停"
                : s.status === "completed"
                  ? "已完成"
                  : "启用中"}{" "}
              · v{s.version} ·{" "}
              {{ once: "一次", daily: "每日", weekly: "每周" }[s.timing.kind]}{" "}
              {s.timing.kind === "once" ? date(s.timing.at) : s.timing.clock}
              {s.timing.kind === "weekly"
                ? ` · 星期${["日", "一", "二", "三", "四", "五", "六"][s.timing.weekday]}`
                : ""}{" "}
              · 下次 {date(s.next_at)}
            </p>
            <div className="flex flex-wrap items-center gap-3">
              <SafeLink
                className="text-sm text-primary underline underline-offset-4"
                href={`/workspace/ai/tasks/${s.task_id}`}
              >
                任务详情
              </SafeLink>
              {s.status !== "completed" && (
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => mutate(s)}
                >
                  {s.status === "paused" ? "恢复计划" : "暂停计划"}
                </Button>
              )}
              <Button
                variant="outline"
                onClick={() => {
                  setSelected(s.id);
                  setTriggerOffset(0);
                }}
              >
                查看触发记录
              </Button>
            </div>
          </article>
        ))
      )}
      <div className="flex gap-3">
        <Button
          disabled={offset === 0}
          onClick={() => setOffset((v) => Math.max(0, v - 50))}
        >
          上一页计划
        </Button>
        <Button
          disabled={rows.length < 50}
          onClick={() => setOffset((v) => v + 50)}
        >
          下一页计划
        </Button>
      </div>
      {selected && (
        <section className="space-y-2 rounded border p-3">
          <h3>真实触发历史</h3>
          {history.error && <p role="alert">{message(history.error)}</p>}
          {history.data?.length === 0 && <p>尚未到期触发。</p>}
          {history.data?.map((r, i) => (
            <p key={i}>
              {date(r.scheduled_at)} · {r.outcome} {r.reason}{" "}
              {r.run_id && (
                <SafeLink
                  className="underline"
                  href={`/workspace/ai/tasks/${rows.find((s) => s.id === selected)?.task_id ?? ""}`}
                >
                  查看执行
                </SafeLink>
              )}
            </p>
          ))}
          <div className="flex gap-3">
            <Button
              disabled={triggerOffset === 0}
              onClick={() => setTriggerOffset((v) => Math.max(0, v - 50))}
            >
              上一页触发
            </Button>
            <Button
              disabled={(history.data?.length ?? 0) < 50}
              onClick={() => setTriggerOffset((v) => v + 50)}
            >
              下一页触发
            </Button>
          </div>
        </section>
      )}
    </section>
  );
}
export function TaskWorkspace({ id }: { id: string }) {
  const { organization } = useOrganization(),
    [selected, setSelected] = useState<string | null>(null),
    [offset, setOffset] = useState(0),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    client = useQueryClient(),
    prefix = organization ? organizationPath(organization.id) : "";
  const task = useQuery({
      queryKey: ["task", organization?.id, id],
      enabled: !!organization,
      queryFn: ({ signal }) =>
        api<TaskRecord>(prefix + `/tasks/${id}`, { signal }),
      refetchInterval: (q) =>
        !q.state.data?.latest || active(q.state.data.latest.status)
          ? 2000
          : false,
    }),
    runs = useQuery({
      queryKey: ["task-runs", organization?.id, id, offset],
      enabled: !!organization,
      queryFn: ({ signal }) =>
        api<TaskRun[]>(prefix + `/tasks/${id}/runs?offset=${offset}&limit=50`, {
          signal,
        }),
      refetchInterval: 2000,
    }),
    historical = useQuery({
      queryKey: ["task-run", organization?.id, selected],
      enabled: !!organization && !!selected,
      queryFn: ({ signal }) =>
        api<TaskRun>(prefix + `/task-runs/${selected}`, { signal }),
      refetchInterval: (q) => (active(q.state.data?.status) ? 2000 : false),
    });
  const t = task.data,
    r = selected ? historical.data : t?.latest;
  async function mutate(action: "cancel" | "retry") {
    if (!t || !r) return;
    setBusy(true);
    setError("");
    try {
      await api(
        prefix +
          (action === "retry"
            ? `/tasks/${id}/retry`
            : `/task-runs/${r.id}/cancel`),
        { method: "POST" },
      );
      setSelected(null);
      await client.invalidateQueries({
        queryKey: ["task", organization?.id, id],
      });
      await client.invalidateQueries({
        queryKey: ["task-runs", organization?.id, id],
      });
      await client.invalidateQueries({ queryKey: ["tasks"] });
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  if (!organization) return <p>请先登录。</p>;
  if (task.isPending) return <p>读取任务…</p>;
  if (task.error || runs.error || historical.error || !t)
    return (
      <p role="alert">
        {task.error || runs.error || historical.error
          ? message(task.error || runs.error || historical.error)
          : "任务不可读。"}
      </p>
    );
  return (
    <div className="space-y-5">
      <SafeLink
        className="inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
        href="/workspace/ai/tasks"
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        返回任务与计划
      </SafeLink>
      <header className="space-y-4 rounded-lg border bg-card p-6 sm:p-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="min-w-0 break-words text-2xl font-semibold">
            {t.title}
          </h1>
          <RunStatus status={r?.status} />
        </div>
        <p className="text-sm text-muted-foreground">
          {delegationLabel(t.delegation)}
        </p>
        <p className="max-w-3xl whitespace-pre-wrap break-words text-sm leading-7">
          {t.instruction}
        </p>
        <p className="break-all text-xs text-muted-foreground">
          原始发起人 {t.initiator_id}
        </p>
      </header>
      <div className="grid min-w-0 gap-6 xl:grid-cols-[minmax(0,1fr)_18rem]">
        <div className="min-w-0 space-y-6">
          <details className="rounded-xl border bg-card p-5">
            <summary className="cursor-pointer font-medium">
              明确委托与目标
            </summary>
            <div className="mt-4 space-y-3 text-sm">
              <p>{delegationLabel(t.delegation)}</p>
              <p className="text-muted-foreground">
                {t.delegation.targets?.length
                  ? "仅允许写入以下目标；其他引用为只读。"
                  : "未选择现有目标，仅允许原委托范围内的新建。"}
              </p>
              {(t.delegation.targets ?? []).map((target) => (
                <p
                  className="break-all rounded-lg bg-muted p-3 font-mono text-xs"
                  key={target}
                >
                  {target}
                </p>
              ))}
              <details>
                <summary className="cursor-pointer text-xs text-muted-foreground">
                  技术委托参数
                </summary>
                <pre className="mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-all text-xs">
                  {JSON.stringify(t.delegation, null, 2)}
                </pre>
              </details>
            </div>
          </details>
          {error && <p role="alert">{error}</p>}
          {!t.latest && !selected ? (
            <p>等待时间计划首次触发；不会立即执行。</p>
          ) : !r ? (
            <p>读取执行…</p>
          ) : (
            <>
              <section className="space-y-5 rounded-xl border bg-card p-6">
                <h2 className="font-semibold">
                  执行 #{r.number} · {labels[r.status] ?? r.status}
                </h2>
                <p>
                  创建 {date(r.created_at)} · 开始 {date(r.started_at)} · 结束{" "}
                  {date(r.finished_at)}
                </p>
                {r.failure && <p role="alert">{r.failure}</p>}
                <div className="flex gap-3">
                  {active(r.status) && (
                    <Button disabled={busy} onClick={() => mutate("cancel")}>
                      取消本次执行
                    </Button>
                  )}
                  {t.latest && !active(t.latest.status) && (
                    <Button disabled={busy} onClick={() => mutate("retry")}>
                      以原发起者重试新 run
                    </Button>
                  )}
                </div>
                <p className="text-xs text-muted-foreground">
                  取消不回滚已提交操作。旧租约或旧 worker
                  不得再次写入；重试重新固定基础版本，不自动重跑。
                </p>
                {r.output && (
                  <div>
                    <h3 className="font-semibold">执行输出</h3>
                    <div className="mt-4 max-h-96 overflow-auto rounded-lg bg-muted/30 p-4">
                      <Markdown
                        source={r.output}
                        organizationID={organization.id}
                      />
                    </div>
                  </div>
                )}
              </section>
              {r.snapshot && (
                <details className="space-y-4 rounded-xl border bg-card p-6">
                  <summary className="cursor-pointer font-semibold">
                    固定执行上下文与版本
                  </summary>
                  <p>
                    {r.snapshot.message_source && (
                      <span className="block">
                        来源群消息：{r.snapshot.message_source.group_id} /{" "}
                        {r.snapshot.message_source.message_id}
                      </span>
                    )}
                    {r.snapshot.agent.name} · {r.snapshot.agent.model} · Agent v
                    {r.snapshot.agent.agent_version} / 连接 v
                    {r.snapshot.agent.connection_version}
                  </p>
                  <pre className="max-h-48 overflow-auto whitespace-pre-wrap text-sm">
                    {r.snapshot.agent.prompt}
                  </pre>
                  {(r.snapshot.skills ?? []).map((s) => (
                    <section key={s.id} className="rounded border p-3">
                      <h3>
                        引用 Skill：{s.name} · v{s.revision}
                      </h3>
                      <p className="break-all text-sm">{s.id}</p>
                      {s.knowledge.map((k) => (
                        <p key={k.id} className="break-all text-sm">
                          知识 {k.id} · v{k.revision} / 文档 {k.document_id} ·
                          修订 {k.document_revision}
                        </p>
                      ))}
                    </section>
                  ))}
                  {r.snapshot.documents.map((d) => (
                    <details key={d.id}>
                      <summary>
                        {d.title} · 基础修订 {d.revision}
                      </summary>
                      <pre className="max-h-64 overflow-auto whitespace-pre-wrap text-sm">
                        {d.body}
                      </pre>
                    </details>
                  ))}
                  {r.snapshot.assets.map((a) => (
                    <p key={a.id}>
                      {a.name} · 固定字节代次 {a.generation}
                    </p>
                  ))}
                </details>
              )}
              <section className="space-y-4 rounded-xl border bg-card p-6">
                <h2 className="font-semibold">已提交的幂等操作</h2>
                {!r.operations?.length && <p>尚无已提交业务操作。</p>}
                {r.operations?.map((o) => (
                  <details key={o.id}>
                    <summary>
                      {o.name} · {o.action} · {o.target_id} ·{" "}
                      {date(o.created_at)}
                    </summary>
                    <pre className="max-h-64 overflow-auto whitespace-pre-wrap text-xs">
                      {o.result}
                    </pre>
                    {o.target_kind === "document" && (
                      <SafeLink
                        className="underline"
                        href={`/workspace/documents/${o.target_id}`}
                      >
                        读取当前文档
                      </SafeLink>
                    )}
                    {o.target_kind === "attachment" && (
                      <SafeLink className="underline" href="/workspace/files">
                        读取当前文件
                      </SafeLink>
                    )}
                  </details>
                ))}
              </section>
              <section className="space-y-4 rounded-xl border bg-card p-6">
                <h2 className="font-semibold">
                  生成产物（提交状态以操作记录为准）
                </h2>
                <p className="text-sm">
                  冲突或取消后的生成参数仍保留；查看或复制不会重新提交。
                </p>
                {!r.artifacts?.length && <p>没有生成产物。</p>}
                {r.artifacts?.map((a) => (
                  <Artifact
                    key={a.id}
                    artifact={a}
                    run={r}
                    onImport={
                      t.delegation.kind === "attachment" &&
                      t.delegation.action === "generate" &&
                      r.status === "succeeded"
                        ? async () => {
                            await api(
                              prefix + `/task-runs/${r.id}/import-attachment`,
                              { method: "POST", body: { artifact_id: a.id } },
                            );
                            await client.invalidateQueries({
                              queryKey: ["task", organization.id, id],
                            });
                            await client.invalidateQueries({
                              queryKey: ["task-run", organization.id, r.id],
                            });
                            await client.invalidateQueries({
                              queryKey: ["assets"],
                            });
                          }
                        : undefined
                    }
                  />
                ))}
              </section>
            </>
          )}
        </div>
        <aside className="min-w-0 self-start xl:sticky xl:top-6">
          <section className="space-y-4 rounded-xl border bg-card p-5">
            <h2 className="font-semibold">执行历史</h2>
            {runs.data?.map((h) => (
              <Button
                variant={r?.id === h.id ? "default" : "outline"}
                key={h.id}
                onClick={() => setSelected(h.id)}
              >
                第 {h.number} 次 · {labels[h.status] ?? h.status}
              </Button>
            ))}
            <div className="flex flex-wrap gap-3">
              <Button onClick={() => setSelected(null)}>查看最新执行</Button>
              <Button
                disabled={offset === 0}
                onClick={() => setOffset((v) => Math.max(0, v - 50))}
              >
                上一页执行
              </Button>
              <Button
                disabled={(runs.data?.length ?? 0) < 50}
                onClick={() => setOffset((v) => v + 50)}
              >
                下一页执行
              </Button>
            </div>
          </section>
        </aside>
      </div>
    </div>
  );
}
function Artifact({
  artifact: a,
  run,
  onImport,
}: {
  artifact: TaskArtifact;
  run: TaskRun;
  onImport?: () => Promise<void>;
}) {
  const [copied, setCopied] = useState(""),
    [importing, setImporting] = useState(false),
    [importError, setImportError] = useState("");
  let body: string | undefined, id: string | undefined;
  try {
    const v = JSON.parse(a.arguments);
    if (typeof v.body === "string") body = v.body;
    if (typeof v.text === "string") body = v.text;
    if (typeof v.id === "string") id = v.id;
  } catch {
    // Keep malformed legacy artifacts readable as plain text rather than executing them.
    // 历史异常产物仍作为纯文本展示，不尝试执行。
  }
  const before = run.snapshot?.documents.find((d) => d.id === id)?.body ?? "";
  return (
    <details className="space-y-4 rounded-lg border bg-muted/20 p-4">
      <summary className="cursor-pointer break-words text-sm font-medium">
        {a.name} ·{" "}
        {run.operations?.some((o) => o.id === a.id) ? "已提交" : "未提交候选"} ·{" "}
        {date(a.created_at)}
      </summary>
      {body !== undefined && <Diff before={before} after={body} />}
      <details>
        <summary className="cursor-pointer text-xs text-muted-foreground">
          查看原始生成参数
        </summary>
        <pre className="mt-3 max-h-72 overflow-auto whitespace-pre-wrap break-all text-xs">
          {a.arguments}
        </pre>
      </details>
      <Button
        variant="outline"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(body ?? a.arguments);
            setCopied("已复制产物，未写入业务数据。");
          } catch {
            setCopied("复制失败，请手工选择内容。");
          }
        }}
      >
        复制生成产物
      </Button>
      {onImport && (
        <p>文件生成与附件登记分开；只有明确导入才登记真实字节与元数据。</p>
      )}
      {onImport && (
        <Button
          disabled={importing || !!a.imported_asset_id}
          onClick={async () => {
            setImporting(true);
            setImportError("");
            try {
              await onImport();
            } catch (e) {
              setImportError(message(e));
            } finally {
              setImporting(false);
            }
          }}
        >
          {a.imported_asset_id
            ? "附件已导入"
            : importing
              ? "导入中…"
              : "明确导入附件库"}
        </Button>
      )}
      {a.imported_asset_id && (
        <p>已导入附件 {a.imported_asset_id}；重复点击不会创建副本。</p>
      )}
      {importError && <p role="alert">{importError}</p>}
      {copied && <p role="status">{copied}</p>}
    </details>
  );
}
