"use client";
import dynamic from "next/dynamic";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import {
  CalendarClock,
  CheckCircle2,
  Columns3,
  FileText,
  ListTodo,
  Play,
  Plus,
  RefreshCw,
  ShieldAlert,
} from "lucide-react";
import { SafeLink, useDemo } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Badge } from "../ui/badge";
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
import {
  boardColumn,
  boardColumns,
  chinaTime,
  latestRun,
  runStates,
  taskStatus,
} from "@/lib/demo/task-policy";
import type { Schedule, TaskInput } from "@/lib/demo/types";

const Diff = dynamic(() => import("../merge-view"), {
  ssr: false,
  loading: () => (
    <p className="text-xs text-muted-foreground">正在加载文档差异…</p>
  ),
});
const blankInput = (): TaskInput => ({
  title: "",
  instruction: "",
  agent: "",
  document: "",
  conversation: "",
  files: [],
  mode: "edit",
  skill: "",
  requiresCommand: false,
});
type ScheduleDraft = Omit<
  Schedule,
  "actor" | "history" | "nextAt" | "timezone"
>;

export function TaskFields({
  value,
  onChange,
}: {
  value: TaskInput;
  onChange: (value: TaskInput) => void;
}) {
  const { state, store } = useDemo();
  const conversation = state.conversations.find(
    (c) => c.id === value.conversation,
  );
  const agents = state.members.filter(
    (m) =>
      m.kind === "agent" &&
      m.status === "active" &&
      (!conversation || conversation.members.includes(m.id)),
  );
  const profile = state.agents.find((a) => a.id === value.agent);
  const documents = state.documents.filter(
    (d) =>
      store.canReadDocument(d) &&
      (!value.agent || store.canReadDocument(d, value.agent)),
  );
  const files = state.assets.filter(
    (a) =>
      a.status === "ready" &&
      store.canReadAsset(a) &&
      (!value.agent || store.canReadAsset(a, value.agent)),
  );
  return (
    <div className="space-y-4">
      <Field label="任务标题">
        <Input
          value={value.title}
          maxLength={200}
          onChange={(e) => onChange({ ...value, title: e.target.value })}
          placeholder="例如：补充协作案例"
        />
      </Field>
      <Field label="任务说明">
        <Textarea
          value={value.instruction}
          maxLength={8000}
          rows={3}
          onChange={(e) => onChange({ ...value, instruction: e.target.value })}
          placeholder="明确目标、证据和预期产出"
        />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Selection
          label="负责 Agent"
          value={value.agent}
          onChange={(id) => {
            const next = state.agents.find((a) => a.id === id);
            onChange({
              ...value,
              agent: id,
              skill: "",
              mode: next?.tools.includes("edit") ? "edit" : "proposal",
              files: value.files.filter((f) => next?.files.includes(f)),
              document: next?.documents.includes(value.document)
                ? value.document
                : "",
            });
          }}
          options={[
            { value: "", label: "选择一个 Agent" },
            ...agents.map((a) => ({ value: a.id, label: a.name })),
          ]}
        />
        <Selection
          label="目标文档"
          value={value.document}
          onChange={(id) => onChange({ ...value, document: id })}
          options={[
            { value: "", label: "生成新文档草稿" },
            ...documents.map((d) => ({
              value: d.id,
              label: `${d.title} · v${d.revision}`,
            })),
          ]}
        />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Selection
          label="结果提交方式"
          value={value.mode ?? "edit"}
          onChange={(mode) =>
            onChange({ ...value, mode: mode as "edit" | "proposal" })
          }
          options={[
            ...(profile?.tools.includes("edit") || !value.document
              ? [{ value: "edit", label: "直接编辑草稿" }]
              : []),
            ...(profile?.tools.includes("proposal")
              ? [{ value: "proposal", label: "提交修改提案" }]
              : []),
          ]}
        />
        <Selection
          label="Skill"
          value={value.skill ?? ""}
          onChange={(skill) => onChange({ ...value, skill })}
          options={[
            { value: "", label: "不使用 Skill" },
            ...state.skills
              .filter((s) => profile?.skills.includes(s.id))
              .map((s) => ({ value: s.id, label: s.name })),
          ]}
        />
      </div>
      <Checks
        label="任务附件（固定版本）"
        values={value.files}
        onChange={(files) => onChange({ ...value, files })}
        options={files.map((f) => ({
          id: f.id,
          name: `${f.name} · v${f.revision}`,
        }))}
      />
      <Selection
        label="工作目录保留策略"
        value={value.retention ?? "inherit"}
        onChange={(retention) =>
          onChange({ ...value, retention: retention as TaskInput["retention"] })
        }
        options={[
          {
            value: "inherit",
            label: `沿用 Agent（${profile?.retainWorkspace ? "保留目录" : "执行后清理"}）`,
          },
          { value: "cleanup", label: "执行后清理（失败或冲突暂留）" },
          { value: "retain", label: "保留目录（仅当前浏览器演示）" },
        ]}
      />
      <label className="flex items-center gap-2 text-xs">
        <input
          type="checkbox"
          checked={value.requiresCommand ?? false}
          onChange={(e) =>
            onChange({ ...value, requiresCommand: e.target.checked })
          }
        />
        需要命令沙箱（合成演示）
      </label>
      <p className="rounded-lg bg-muted p-3 text-xs leading-6">
        默认直接保存新草稿版本，发布快照不变。冲突会保留结果；Skill 不扩大权限。
        {value.requiresCommand && (
          <span className="block">
            {profile?.sandbox === "demo" && profile.tools.includes("execute")
              ? "已选择演示沙箱，不执行真实命令。"
              : "命令沙箱未配置或未获授权，执行将明确受阻。"}
          </span>
        )}
      </p>
    </div>
  );
}

export function TaskLauncher({
  documentId = "",
  conversationId = "",
  disabled = false,
  sourceMessage,
  initialInstruction = "",
  label = "分派任务",
}: {
  documentId?: string;
  conversationId?: string;
  disabled?: boolean;
  sourceMessage?: string;
  initialInstruction?: string;
  label?: string;
}) {
  const { state, store } = useDemo(),
    action = useAction();
  const [open, setOpen] = useState(false),
    [input, setInput] = useState<TaskInput>(blankInput),
    [result, setResult] = useState("");
  function launch() {
    const c = state.conversations.find((c) => c.id === conversationId);
    const agent = state.agents.find(
      (a) =>
        state.members.some((m) => m.id === a.id && m.status === "active") &&
        (!c || c.members.includes(a.id)) &&
        a.tools.includes(documentId || c?.document ? "edit" : "draft"),
    );
    setInput({
      ...blankInput(),
      agent: agent?.id ?? "",
      document: documentId || c?.document || "",
      conversation: conversationId,
      sourceMessage,
      instruction: initialInstruction,
      files:
        c?.files.filter(
          (id) =>
            agent?.files.includes(id) &&
            state.assets.some((a) => a.id === id && store.canReadAsset(a)),
        ) ?? [],
    });
    setResult("");
    action.setMessage("");
    setOpen(true);
  }
  return (
    <>
      <Button size="sm" variant="outline" disabled={disabled} onClick={launch}>
        <ListTodo className="size-4" />
        {label}
      </Button>
      <Modal
        title="分派文档任务"
        description="一个任务指定一个 Agent。每次执行固定基础版本和附件版本，真实后台尚未接入。"
        open={open}
        onClose={() => setOpen(false)}
      >
        <TaskFields value={input} onChange={setInput} />
        {action.message && (
          <p role="status" className="text-sm">
            {action.message}
          </p>
        )}
        {result && (
          <SafeLink
            href="/workspace/ai/tasks"
            className="text-xs text-primary underline"
            onNavigate={() => setOpen(false)}
          >
            查看已分派任务
          </SafeLink>
        )}
        <Button
          disabled={action.busy || Boolean(result)}
          onClick={() =>
            action.run(() => {
              setResult(store.createTask(input));
            }, "演示任务已分派；路由切换保持，关闭浏览器或刷新将重置。")
          }
        >
          确认分派
        </Button>
      </Modal>
    </>
  );
}

export function TasksPage() {
  const { state, store } = useDemo(),
    action = useAction();
  const [view, setView] = useState("list"),
    [query, setQuery] = useState(""),
    [filter, setFilter] = useState("all"),
    [agent, setAgent] = useState("all"),
    [source, setSource] = useState("all"),
    [page, setPage] = useState(1),
    [selected, setSelected] = useState(""),
    [selectedRun, setSelectedRun] = useState(""),
    [detailTab, setDetailTab] = useState("execution"),
    [scheduleDraft, setScheduleDraft] = useState<ScheduleDraft | null>(null),
    [scheduleHistory, setScheduleHistory] = useState("");
  const visible = state.tasks.filter((t) => store.canViewTask(t));
  const tasks =
    state.scenario === "empty"
      ? []
      : visible.filter(
          (t) =>
            `${t.title} ${t.instruction}`.includes(query) &&
            (filter === "all" || taskStatus(state, t) === filter) &&
            (agent === "all" || t.agent === agent) &&
            (source === "all" || t.source === source),
        );
  const schedules =
    state.scenario === "empty"
      ? []
      : state.schedules.filter(
          (s) => s.actor === state.actorId || store.canManage(),
        );
  const params = useSearchParams();
  const task = visible.find((t) => t.id === (selected || params.get("task"))),
    runs = task
      ? state.runs
          .filter((r) => r.taskId === task.id)
          .sort((a, b) => b.attempt - a.attempt)
      : [],
    run = runs.find((r) => r.id === selectedRun) ?? runs[0];
  const canSeeResult = Boolean(
    task && run && store.canViewRunResult(task, run),
  );
  const history = schedules.find((s) => s.id === scheduleHistory);
  function selectTask(id: string) {
    const t = visible.find((t) => t.id === id);
    setSelected(id);
    setSelectedRun(t ? (latestRun(state, t)?.id ?? "") : "");
    setDetailTab("execution");
    action.setMessage("");
  }
  function newSchedule() {
    const agent = state.agents.find((a) =>
      state.members.some((m) => m.id === a.id && m.status === "active"),
    );
    setScheduleDraft({
      id: crypto.randomUUID(),
      name: "",
      enabled: true,
      kind: "daily",
      date: chinaTime(new Date().toISOString()).slice(0, 10),
      time: "09:00",
      weekday: 1,
      input: { ...blankInput(), agent: agent?.id ?? "" },
    });
    action.setMessage("");
  }
  const stats = [
    [ListTodo, "任务", visible.length],
    [
      RefreshCw,
      "运行中",
      visible.filter((t) => taskStatus(state, t) === "running").length,
    ],
    [
      ShieldAlert,
      "待处理",
      visible.filter((t) => boardColumn(state, t) === "attention").length,
    ],
    [CalendarClock, "定时计划", schedules.length],
  ] as const;
  return (
    <ModulePage
      title="任务管理"
      description="任务记录目标，每次执行记录尝试。列表、状态看板和定时计划共享同一份事实，发布仍由人类决定。"
      message={action.message}
      actions={
        <>
          <Button size="sm" variant="outline" onClick={newSchedule}>
            <Plus className="size-4" />
            新建计划
          </Button>
          <TaskLauncher />
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        {stats.map(([Icon, label, count]) => (
          <div
            key={label}
            className="flex items-center gap-3 rounded-xl border bg-card p-4"
          >
            <Icon className="size-5 shrink-0 text-primary" />
            <div>
              <p className="text-xs text-muted-foreground">{label}</p>
              <p className="mt-1 text-xl font-semibold">{count}</p>
            </div>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap gap-2 border-b pb-3">
        {[
          ["list", "任务列表", ListTodo],
          ["board", "状态看板", Columns3],
          ["schedules", "定时计划", CalendarClock],
        ].map(([value, name, Icon]) => {
          const Component = Icon as typeof ListTodo;
          return (
            <Button
              key={String(value)}
              size="sm"
              aria-pressed={view === value}
              className="transition-none"
              variant={view === value ? "default" : "ghost"}
              onClick={() => {
                setView(String(value));
                setPage(1);
              }}
            >
              <Component className="size-4" />
              {String(name)}
            </Button>
          );
        })}
      </div>
      {view !== "schedules" && (
        <>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <Field label="搜索任务">
              <Input
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setPage(1);
                }}
                placeholder="任务目标或说明"
              />
            </Field>
            <Selection
              label="任务状态"
              value={filter}
              onChange={(v) => {
                setFilter(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部状态" },
                ...Object.entries(runStates).map(([value, label]) => ({
                  value,
                  label,
                })),
              ]}
            />
            <Selection
              label="Agent 筛选"
              value={agent}
              onChange={(v) => {
                setAgent(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部 Agent" },
                ...state.members
                  .filter((m) => m.kind === "agent")
                  .map((m) => ({ value: m.id, label: m.name })),
              ]}
            />
            <Selection
              label="任务来源"
              value={source}
              onChange={(v) => {
                setSource(v);
                setPage(1);
              }}
              options={[
                { value: "all", label: "全部来源" },
                { value: "manual", label: "手动分派" },
                { value: "schedule", label: "定时计划" },
              ]}
            />
          </div>
          {view === "list" ? (
            <>
              {!tasks.length ? (
                <ModuleEmpty title="没有匹配的任务" />
              ) : (
                <div className="overflow-hidden rounded-xl border bg-card">
                  <div className="hidden grid-cols-[minmax(0,2fr)_1fr_100px_100px_90px] gap-3 border-b bg-muted/40 px-5 py-3 text-xs text-muted-foreground lg:grid">
                    <span>任务与目标</span>
                    <span>负责 Agent</span>
                    <span>最近执行</span>
                    <span>来源</span>
                    <span>执行次数</span>
                  </div>
                  {tasks.slice((page - 1) * 8, page * 8).map((t) => {
                    const r = latestRun(state, t);
                    return (
                      <button
                        key={t.id}
                        onClick={() => selectTask(t.id)}
                        className="grid w-full gap-3 border-b p-4 text-left last:border-0 hover:bg-muted/40 sm:grid-cols-2 lg:grid-cols-[minmax(0,2fr)_1fr_100px_100px_90px] lg:items-center lg:px-5"
                      >
                        <span className="min-w-0">
                          <span className="block text-sm font-semibold">
                            {t.title}
                          </span>
                          <span className="mt-1 block truncate text-xs text-muted-foreground">
                            {t.document
                              ? (state.documents.find(
                                  (d) =>
                                    d.id === t.document &&
                                    store.canReadDocument(d),
                                )?.title ?? "文档不可访问")
                              : "新文档草稿"}{" "}
                            · {t.mode === "edit" ? "直接编辑" : "修改提案"}
                          </span>
                        </span>
                        <span className="flex items-center gap-2 text-xs">
                          <Avatar
                            member={state.members.find((m) => m.id === t.agent)}
                          />
                          {state.members.find((m) => m.id === t.agent)?.name}
                        </span>
                        <span>
                          <Badge variant="secondary">
                            {runStates[r?.status ?? "queued"]}
                          </Badge>
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {t.source === "schedule" ? "定时计划" : "手动分派"}
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {state.runs.filter((r) => r.taskId === t.id).length}{" "}
                          次执行
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
              <ListPager total={tasks.length} page={page} onChange={setPage} />
            </>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              {boardColumns.map((column) => (
                <section
                  key={column.id}
                  aria-label={column.name}
                  className="min-w-0 rounded-xl border bg-muted/30 p-3"
                >
                  <h2 className="mb-3 flex items-center justify-between text-sm font-semibold">
                    {column.name}
                    <span className="text-xs text-muted-foreground">
                      {
                        tasks.filter((t) => boardColumn(state, t) === column.id)
                          .length
                      }
                    </span>
                  </h2>
                  <div className="space-y-3">
                    {tasks
                      .filter((t) => boardColumn(state, t) === column.id)
                      .map((t) => (
                        <button
                          key={t.id}
                          onClick={() => selectTask(t.id)}
                          className="w-full rounded-lg border bg-card p-3 text-left hover:border-primary/40"
                        >
                          <p className="text-xs font-semibold leading-6">
                            {t.title}
                          </p>
                          <p className="mt-2 text-[11px] text-muted-foreground">
                            {state.members.find((m) => m.id === t.agent)?.name}
                          </p>
                          <Badge variant="secondary" className="mt-3">
                            {runStates[taskStatus(state, t)]}
                          </Badge>
                        </button>
                      ))}
                    {!tasks.some(
                      (t) => boardColumn(state, t) === column.id,
                    ) && (
                      <p className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                        暂无任务
                      </p>
                    )}
                  </div>
                </section>
              ))}
            </div>
          )}
        </>
      )}
      {view === "schedules" && (
        <>
          <p className="rounded-lg border bg-accent p-3 text-xs leading-6 text-accent-foreground">
            Asia/Shanghai ·
            显式模拟触发，不运行浏览器定时调度。同计划不重叠，错过不补跑；暂停不取消已有执行。
          </p>
          {!schedules.length ? (
            <ModuleEmpty title="还没有定时计划" />
          ) : (
            <div className="grid gap-4 lg:grid-cols-2">
              {schedules.map((s) => (
                <Panel key={s.id} title={s.name}>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <Badge variant="secondary">
                      {s.enabled ? "已启用" : "已暂停"}
                    </Badge>
                    <span className="text-xs text-muted-foreground">
                      {
                        { once: "一次性", daily: "每天", weekly: "每周" }[
                          s.kind
                        ]
                      }{" "}
                      {s.kind === "weekly"
                        ? `星期${["日", "一", "二", "三", "四", "五", "六"][s.weekday]}`
                        : ""}{" "}
                      {s.time}
                    </span>
                  </div>
                  <p className="mt-3 text-sm">{s.input.title}</p>
                  <p className="mt-2 text-xs text-muted-foreground">
                    下次触发：{s.enabled ? chinaTime(s.nextAt) : "暂停，不触发"}
                  </p>
                  <div className="mt-4 flex flex-wrap gap-2">
                    <Button
                      size="sm"
                      disabled={!s.enabled || action.busy}
                      onClick={() =>
                        action.run(() => {
                          const id = store.triggerSchedule(s.id);
                          if (id) setSelected(id);
                        }, "已模拟触发；重叠时会记录跳过，不创建重复任务。")
                      }
                    >
                      <Play className="size-3" />
                      模拟触发
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        action.run(
                          () => store.setScheduleEnabled(s.id, !s.enabled),
                          s.enabled
                            ? "计划已暂停，已有执行不受影响。"
                            : "计划已启用，从下次触发开始。",
                        )
                      }
                    >
                      {s.enabled ? "暂停计划" : "启用计划"}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setScheduleDraft({
                          id: s.id,
                          name: s.name,
                          enabled: s.enabled,
                          kind: s.kind,
                          date: s.date,
                          time: s.time,
                          weekday: s.weekday,
                          input: structuredClone(s.input),
                        });
                      }}
                    >
                      编辑计划
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setScheduleHistory(s.id)}
                    >
                      触发历史
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        if (
                          window.confirm(
                            "删除计划会停止未来触发，保留已有任务与执行记录。继续吗？",
                          )
                        )
                          void action.run(() => store.deleteSchedule(s.id));
                      }}
                    >
                      删除计划
                    </Button>
                  </div>
                </Panel>
              ))}
            </div>
          )}
        </>
      )}
      <p className="text-xs leading-6 text-muted-foreground">
        合成后台演示 ·
        路由切换保持，关闭浏览器或刷新重置。真实服务端调度、Eino、MCP
        与操作系统沙箱尚未接入。
      </p>
      <Modal
        title="任务详情与执行记录"
        open={Boolean(task)}
        onClose={() => setSelected("closed")}
        description="任务身份保持不变，重试创建新的执行记录。工作副本与差异仅向当前有权访问的身份展示。"
      >
        {task && run && (
          <div className="space-y-4">
            <h3 className="font-semibold">{task.title}</h3>
            <p className="whitespace-pre-wrap text-sm leading-7">
              {task.instruction}
            </p>
            <Selection
              label="执行记录"
              value={run.id}
              onChange={setSelectedRun}
              options={runs.map((r) => ({
                value: r.id,
                label: `第 ${r.attempt} 次 · ${runStates[r.status]} · ${chinaTime(r.startedAt)}`,
              }))}
            />
            <div className="flex flex-wrap gap-2">
              <Badge variant="secondary">
                {runStates[run.status]}
                {run.takenOver ? " · 人工接管" : ""}
              </Badge>
              <Badge variant="secondary">基础版本 v{run.base}</Badge>
              <Badge variant="secondary">
                {task.source === "schedule" ? "定时计划" : "手动分派"}
              </Badge>
            </div>
            <div className="flex flex-wrap gap-2">
              {[
                ["execution", "执行记录"],
                ["workspace", "工作副本"],
                ["result", "修改结果"],
              ].map(([value, label]) => (
                <Button
                  key={value}
                  size="sm"
                  variant={detailTab === value ? "default" : "ghost"}
                  onClick={() => setDetailTab(value)}
                >
                  {label}
                </Button>
              ))}
            </div>
            {detailTab === "execution" && (
              <ol className="space-y-3 rounded-lg bg-muted p-4">
                {run.logs.map((log, i) => (
                  <li key={i} className="flex gap-2 text-xs leading-6">
                    <CheckCircle2 className="mt-1 size-3 shrink-0 text-primary" />
                    {log}
                  </li>
                ))}
              </ol>
            )}
            {detailTab !== "execution" && !canSeeResult && (
              <p role="status" className="rounded-lg border p-4 text-sm">
                当前文档或附件权限不可用，工作副本与结果已隐藏。
              </p>
            )}
            {detailTab === "workspace" && canSeeResult && (
              <div className="space-y-3 rounded-lg bg-muted p-4 text-xs leading-6">
                {run.directory && (
                  <div className="rounded-lg border p-3 space-y-2">
                    <code className="block break-all">
                      {run.directory.path}
                    </code>
                    <p>
                      {run.directory.retain ? "保留目录" : "执行后清理"} ·{" "}
                      {
                        {
                          active: "运行中",
                          retained: "已保留",
                          exception: "异常暂留",
                          cleaned: "已清理",
                        }[run.directory.status]
                      }
                    </p>
                    {run.directory.status !== "cleaned" && (
                      <SafeLink
                        href={`/workspace/files?folder=${run.directory.id}`}
                        className="text-primary underline"
                      >
                        在文件管理中打开
                      </SafeLink>
                    )}
                    {!["queued", "running"].includes(run.status) &&
                      run.directory.status !== "cleaned" && (
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            if (
                              window.confirm(
                                "清理工作目录？执行结果和源文件仍保留。",
                              )
                            )
                              void action.run(() =>
                                store.cleanRunDirectory(run.id),
                              );
                          }}
                        >
                          清理工作目录
                        </Button>
                      )}
                    <p className="text-muted-foreground">
                      下面为独立执行快照，清理目录后仍可查看；浏览器刷新重置全部演示状态。
                    </p>
                  </div>
                )}
                <p className="font-semibold">演示工作区 · 受控副本</p>
                {run.workspace.document && (
                  <p className="break-all">
                    documents/{run.workspace.document.id}.md · v{run.base}
                  </p>
                )}
                {run.workspace.files.map((f) => (
                  <p key={f.id} className="break-all">
                    attachments/{f.id}/v{f.revision}/{f.name}
                  </p>
                ))}
                <p>
                  无宿主机路径、数据库或模型密钥。
                  {task.requiresCommand
                    ? "命令在合成沙箱中模拟，未实际执行。"
                    : "仅受控业务工具；路径范围不是操作系统沙箱。"}
                </p>
                <p>
                  Skill：
                  {state.skills.find((s) => s.id === task.skill)?.name ??
                    "未使用"}
                  {run.skillSnapshot && (
                    <span> · 执行固定 v{run.skillSnapshot.version}</span>
                  )}
                </p>
                {run.skillSnapshot &&
                  store.canViewSkill(
                    run.skillSnapshot.id,
                    undefined,
                    run.skillSnapshot.version,
                  ) && (
                    <details>
                      <summary className="cursor-pointer">
                        执行固定的 Skill 与知识引用
                      </summary>
                      <pre className="whitespace-pre-wrap break-words">
                        {run.skillSnapshot.instruction}
                      </pre>
                      {run.skillSnapshot.knowledge.map((k) =>
                        store.canViewKnowledge(k.id, undefined, k.version) ? (
                          <SafeLink
                            key={k.id}
                            href={`/workspace/knowledge?knowledge=${k.id}&version=${k.version}`}
                            className="block text-primary underline"
                          >
                            知识{" "}
                            {state.knowledge.find((v) => v.id === k.id)?.title}{" "}
                            · v{k.version}
                          </SafeLink>
                        ) : (
                          <p key={k.id}>知识来源不可访问。</p>
                        ),
                      )}
                    </details>
                  )}
                {task.sourceMessage && (
                  <p className="break-all">来源群消息：{task.sourceMessage}</p>
                )}
              </div>
            )}
            {detailTab === "result" &&
              canSeeResult &&
              (run.output ? (
                <div className="space-y-4">
                  <Diff
                    before={
                      run.workspace.document
                        ? `${run.workspace.document.title}\n\n${run.workspace.document.body}`
                        : ""
                    }
                    after={`${run.output.title}\n\n${run.output.body}`}
                  />
                  {run.output.attachments.map((a, i) => (
                    <div key={i} className="rounded-lg border p-3 text-xs">
                      <p className="flex items-center gap-2">
                        <FileText className="size-4" />
                        {a.name} · 合成附件
                      </p>
                      <p className="mt-2 text-muted-foreground">
                        {a.imported
                          ? "已进入文件添加流程，旧版本不变。"
                          : "待明确导入到文件库。"}
                      </p>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={Boolean(a.imported)}
                        className="mt-3"
                        onClick={() =>
                          action.run(
                            () => store.importRunAttachment(run.id, i),
                            "已导入演示附件，可在文件管理查看。",
                          )
                        }
                      >
                        导入附件
                      </Button>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-xs text-muted-foreground">
                  尚未产生可查看结果。
                </p>
              ))}
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              {run.id === runs[0]?.id &&
                [
                  "queued",
                  "running",
                  "failed",
                  "blocked",
                  "conflicted",
                ].includes(run.status) && (
                  <>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        action.run(
                          () => store.cancelTask(task.id),
                          "执行已取消，任务与历史保留。",
                        )
                      }
                    >
                      取消任务
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        action.run(
                          () => store.cancelTask(task.id, true),
                          "已交由人类接管。",
                        )
                      }
                    >
                      人工接管
                    </Button>
                  </>
                )}
              {run.id === runs[0]?.id &&
                ["failed", "blocked", "conflicted", "cancelled"].includes(
                  run.status,
                ) && (
                  <Button
                    size="sm"
                    onClick={() =>
                      action.run(() => {
                        store.retryTask(task.id);
                        const current = store.getSnapshot();
                        setSelectedRun(latestRun(current, task)?.id ?? "");
                      }, "同一任务已创建新的执行，历史结果保留。")
                    }
                  >
                    重试任务
                  </Button>
                )}
              {run.status === "conflicted" &&
                run.output &&
                !run.proposal &&
                canSeeResult && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      action.run(
                        () => store.convertRunToProposal(run.id),
                        "已转为修改提案；原草稿保持不变。",
                      )
                    }
                  >
                    转为修改提案
                  </Button>
                )}
              {canSeeResult &&
                (run.result || (run.takenOver && task.document)) && (
                  <Button asChild size="sm">
                    <SafeLink
                      href={`/workspace/documents/${run.result || task.document}`}
                    >
                      {run.result ? "查看文档／提案" : "继续人工编辑"}
                    </SafeLink>
                  </Button>
                )}
            </div>
          </div>
        )}
      </Modal>
      <Modal
        title="定时计划设置"
        open={Boolean(scheduleDraft)}
        onClose={() => setScheduleDraft(null)}
        description="Asia/Shanghai · 一次性、每天、每周。只演示显式触发，不开启真实调度。"
      >
        {scheduleDraft && (
          <div className="space-y-4">
            <Field label="计划名称">
              <Input
                value={scheduleDraft.name}
                onChange={(e) =>
                  setScheduleDraft({ ...scheduleDraft, name: e.target.value })
                }
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Selection
                label="重复方式"
                value={scheduleDraft.kind}
                onChange={(kind) =>
                  setScheduleDraft({
                    ...scheduleDraft,
                    kind: kind as Schedule["kind"],
                  })
                }
                options={[
                  { value: "once", label: "一次性" },
                  { value: "daily", label: "每天" },
                  { value: "weekly", label: "每周" },
                ]}
              />
              <Field label="执行时间">
                <Input
                  type="time"
                  value={scheduleDraft.time}
                  onChange={(e) =>
                    setScheduleDraft({ ...scheduleDraft, time: e.target.value })
                  }
                />
              </Field>
            </div>
            {scheduleDraft.kind === "once" && (
              <Field label="执行日期">
                <Input
                  type="date"
                  value={scheduleDraft.date}
                  onChange={(e) =>
                    setScheduleDraft({ ...scheduleDraft, date: e.target.value })
                  }
                />
              </Field>
            )}
            {scheduleDraft.kind === "weekly" && (
              <Selection
                label="执行星期"
                value={String(scheduleDraft.weekday)}
                onChange={(v) =>
                  setScheduleDraft({ ...scheduleDraft, weekday: Number(v) })
                }
                options={["日", "一", "二", "三", "四", "五", "六"].map(
                  (s, value) => ({ value: String(value), label: `星期${s}` }),
                )}
              />
            )}
            <TaskFields
              value={scheduleDraft.input}
              onChange={(input) =>
                setScheduleDraft({ ...scheduleDraft, input })
              }
            />
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <Button
              disabled={action.busy}
              onClick={async () => {
                if (
                  await action.run(
                    () => store.saveSchedule(scheduleDraft),
                    "计划已保存，等待明确模拟触发。",
                  )
                ) {
                  setScheduleDraft(null);
                  setView("schedules");
                }
              }}
            >
              保存计划
            </Button>
          </div>
        )}
      </Modal>
      <Modal
        title="计划触发历史"
        open={Boolean(history)}
        onClose={() => setScheduleHistory("")}
      >
        {history && (
          <div className="space-y-3">
            <p className="text-sm font-semibold">{history.name}</p>
            {history.history.map((h, i) => (
              <div key={i} className="rounded-lg border p-3 text-xs leading-6">
                <p>
                  {chinaTime(h.at)} ·{" "}
                  {h.status === "created" ? "已创建任务" : "已跳过"}
                </p>
                <p>{h.reason}</p>
                {h.taskId && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setScheduleHistory("");
                      selectTask(h.taskId!);
                    }}
                  >
                    查看触发任务
                  </Button>
                )}
              </div>
            ))}
            {!history.history.length && (
              <p className="text-xs text-muted-foreground">还没有触发记录。</p>
            )}
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}
