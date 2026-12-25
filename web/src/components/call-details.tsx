"use client";
import { useState, useId } from "react";
import { RefreshCcw, Search } from "lucide-react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Charts, impacts, type Report } from "./call-charts";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogDescription,
} from "./ui/dialog";
import { CallDiff, type Change } from "./call-diff";
import {
  KeyRound,
  Crosshair,
  GitCompareArrows,
  ArrowRight,
  CheckCircle2,
  CircleX,
} from "lucide-react";
import { useData } from "./desk-data";
import { api, message } from "@/lib/api/client";

export function DailyPlot({
  days,
  end,
  trend,
  label,
  unit,
}: {
  days: number;
  end: number;
  trend: Record<string, number>;
  label: string;
  unit: string;
}) {
  const [idx, hover] = useState<number>();
  const area = useId();
  const today = new Date(end);
  const dates = Array.from({ length: days }, (_, i) =>
    new Date(today.getTime() - (days - 1 - i) * 86400000)
      .toISOString()
      .slice(0, 10),
  );
  const points = dates.map((k) => trend[k] || 0),
    max = Math.max(2, ...points);
  const x = (i: number) => 6 + (i * 588) / (days - 1),
    y = (v: number) => 165 - (150 * v) / max;
  const line = points.map((v, i) => x(i) + "," + y(v)).join(" ");
  const selected = idx !== undefined && dates[idx] ? idx : days - 1;
  return (
    <>
      <small>
        {dates[selected]} · {label} {points[selected].toLocaleString()} {unit} /
        周期内共 {points.reduce((a, b) => a + b, 0).toLocaleString()} {unit}
      </small>
      <svg
        className="plot"
        viewBox="0 0 600 180"
        preserveAspectRatio="none"
        role="slider"
        tabIndex={0}
        aria-valuemin={1}
        aria-valuemax={days}
        aria-valuenow={selected + 1}
        aria-valuetext={dates[selected] + label + points[selected] + unit}
        onKeyDown={(e) => {
          if (["ArrowLeft", "ArrowRight"].includes(e.key)) {
            e.preventDefault();
            hover(
              Math.max(
                0,
                Math.min(days - 1, selected + (e.key === "ArrowLeft" ? -1 : 1)),
              ),
            );
          }
        }}
        aria-label={"每日" + label + "数量"}
        onPointerLeave={() => hover(undefined)}
        onPointerMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          hover(
            Math.round(((e.clientX - rect.left) / rect.width) * (days - 1)),
          );
        }}
      >
        <defs>
          <linearGradient id={area} x2="0" y2="1">
            <stop stopColor="currentColor" stopOpacity=".22" />
            <stop offset="1" stopColor="currentColor" stopOpacity=".02" />
          </linearGradient>
        </defs>
        {[15, 65, 115, 165].map((j) => (
          <path
            d={"M6 " + j + "h588"}
            key={j}
            stroke="var(--border)"
            strokeDasharray="4 4"
          />
        ))}
        <polygon points={"6,165 " + line + " 594,165"} fill={`url(#${area})`} />
        <polyline
          points={line}
          stroke="currentColor"
          strokeWidth="2"
          fill="none"
        />
        <path
          stroke="currentColor"
          strokeOpacity=".4"
          strokeDasharray="3 4"
          d={`M${x(selected)} 10V165`}
        />
        <circle
          stroke="var(--card)"
          strokeWidth="2"
          cx={x(selected)}
          cy={y(points[selected])}
          r="5"
          fill="currentColor"
        />
      </svg>
      <div className="row">
        {dates.map((d, i) =>
          i % Math.ceil((days - 1) / 5) === 0 || i === days - 1 ? (
            <small key={d}>{d.slice(5)}</small>
          ) : null,
        )}
      </div>
    </>
  );
}
type Entry = {
  Source: "AI" | "MCP";
  DurationMS: number | null;
  Tokens: number;
  InputTokens: number | null;
  OutputTokens: number | null;
  TokenID: string;
  ID: string;
  Name: string;
  Operation: string;
  Target: string;
  TargetName: string;
  Failure: string;
  Created: number;
  Success: boolean;
};
const kindNames: Record<string, string> = {
  chat: "站内问答",
  summary: "文章摘要",
  test: "连接测试",
};
const operations: Record<string, string> = {
  dashboard: "查看控制台",
  articles: "搜索文章",
  article: "读取文章",
  revisions: "查看文章版本",
  delete_revisions: "删除历史版本",
  save_draft: "保存文章草稿",
  publish: "发布文章",
  unpublish: "撤回文章",
  delete_article: "删除文章",
  terms: "查询分类和标签",
  create_term: "创建分类或标签",
  update_term: "更新分类或标签",
  delete_term: "删除分类或标签",
  comments: "查询评论",
  moderate: "审核评论",
  delete_comment: "删除评论",
  friend_links: "查询友链",
  create_friend_link: "添加友链",
  update_friend_link: "更新友链",
  delete_friend_link: "删除友链",
  site: "读取站点设置",
  save_site: "保存站点设置",
  update_site: "更新站点设置",
  summarize: "生成文章摘要",
  files: "搜索媒体",
  file: "查看附件",
  references: "查询附件引用",
  download: "下载附件",
  upload: "上传附件",
  upload_bytes: "写入附件数据",
  cancel_upload: "取消上传",
  rename_file: "重命名附件",
  file_visibility: "修改附件可见性",
  delete_file: "删除附件",
  list_builtin_pages: "查询内置页面",
  list_pages: "查看页面列表",
  get_page: "读取页面",
  page_revisions: "查看页面版本",
  preview_page: "预览页面",
  create_page: "创建页面",
  update_page: "编辑页面",
  reset_page: "重置页面",
  restore_page: "恢复页面版本",
  publish_page: "发布页面",
  unpublish_page: "撤回页面",
  delete_page: "删除页面",
};
function operation(name: string): string {
  if (name.startsWith("batch_")) return "批量" + operation(name.slice(6));
  return Object.hasOwn(operations, name) ? operations[name] : "调用工具";
}

type Filters = Record<string, string>;
const dayMS = 86400000;
const iso = (t: number) => new Date(t).toISOString().slice(0, 10);
const filterNames: Filters = {
  source: "来源",
  status: "结果",
  token: "密钥",
  operation: "操作",
  hour: "时段",
  impact: "影响",
  group: "类型",
  failure: "失败原因",
  latency: "耗时",
  q: "搜索",
  day: "日期",
  target: "文章",
};
const statusNames: Filters = { ok: "成功", failed: "失败" };
const label = (key: string) =>
  Object.hasOwn(kindNames, key)
    ? kindNames[key]
    : operation(key) === "调用工具"
      ? key
      : operation(key);

export function CallDetails() {
  const [today] = useState(() => iso(Date.now()));
  const endTime = Date.parse(today),
    oldest = iso(endTime - 364 * dayMS);
  const [period, setPeriod] = useState("30");
  const [range, setRange] = useState({
    start: iso(endTime - 29 * dayMS),
    end: today,
  });
  const [filters, setFilters] = useState<Filters>({});
  const [pages, go] = useState<string[]>([""]);
  const [event, inspect] = useState<Entry>();
  const [search, setSearch] = useState("");
  const { day, ...params } = filters;
  const start = day || range.start,
    end = day || range.end;
  const dates = Array.from(
    { length: 1 + (Date.parse(end) - Date.parse(start)) / dayMS },
    (_, i) => iso(Date.parse(start) + i * dayMS),
  );
  const url =
    "/admin/calls?" +
    new URLSearchParams({ ...params, start, end, cursor: pages.at(-1)! });
  const result = useQuery({
    queryKey: [url],
    queryFn: ({ signal }) =>
      api<Report & { Rows: Entry[]; Next: string }>(url, { signal }),
    placeholderData: keepPreviousData,
  });
  const keys = useData<{
    tokens: { ID: string; Name: string; LastUsed: number }[];
  }>("/admin/mcp/tokens");
  const data = result.data;
  const options = new Map(keys.data?.tokens.map((k) => [k.ID, k.Name]));
  for (const [id, k] of Object.entries(data?.Keys ?? {}))
    if (!options.has(id)) options.set(id, k.Name);
  function apply(next: Filters) {
    go([""]);
    setFilters(
      Object.fromEntries(Object.entries(next).filter(([, v]) => v !== "")),
    );
  }
  function pick(change: Filters) {
    const next = { ...filters, ...change };
    if (change.operation)
      next.source = kindNames[change.operation] ? "AI" : "MCP";
    if (change.token || change.group || change.impact || change.target)
      next.source = "MCP";
    if (next.source && next.source !== filters.source) {
      if (next.source === "AI")
        for (const key of ["group", "token", "impact", "target"])
          delete next[key];
      if (!change.operation) delete next.operation;
    }
    if (change.status === "ok") delete next.failure;
    if (change.failure) next.status = "failed";
    apply(next);
  }
  function reset() {
    apply({});
    setSearch("");
  }
  function changeRange(start: string, end: string) {
    setRange({ start, end });
    pick({ day: "" });
  }
  function chip(key: string, value: string) {
    switch (key) {
      case "status":
        return statusNames[value];
      case "token":
        return (options.get(value) ?? "密钥") + " · " + value.slice(-6);
      case "operation":
        return label(value);
      case "impact":
        return impacts[value];
      case "hour":
        return value + ":00 UTC";
      case "latency":
        return value === "measured" ? "已有采样" : value;
      default:
        return value;
    }
  }
  const count = data ? data.Current.AI + data.Current.MCP - data.Legacy : 0;
  return (
    <div className="call-details" id="monitor-start">
      <div className="row monitor-title">
        <div>
          <h1>调用监控与审计</h1>
          <small>UTC · 最近 365 天 · 环比上一个等长周期</small>
        </div>
        <div className="monitor-actions">
          {period === "custom" && (
            <>
              <input
                aria-label="开始日期"
                type="date"
                min={oldest}
                max={range.end}
                value={range.start}
                onChange={(e) => {
                  if (e.target.value && e.target.validity.valid)
                    changeRange(e.target.value, range.end);
                }}
              />
              <input
                aria-label="结束日期"
                type="date"
                min={range.start}
                max={today}
                value={range.end}
                onChange={(e) => {
                  if (e.target.value && e.target.validity.valid)
                    changeRange(range.start, e.target.value);
                }}
              />
            </>
          )}
          <select
            aria-label="调用统计周期"
            value={period}
            onChange={(e) => {
              setPeriod(e.target.value);
              if (e.target.value !== "custom")
                changeRange(
                  iso(endTime - (+e.target.value - 1) * dayMS),
                  today,
                );
            }}
          >
            {[7, 30, 90, 365].map((n) => (
              <option key={n} value={n}>
                近 {n} 天
              </option>
            ))}
            <option value="custom">自定义日期</option>
          </select>
          <button
            aria-label="刷新调用详情"
            disabled={result.isFetching}
            onClick={() => {
              void result.refetch();
              void keys.refetch();
            }}
          >
            <RefreshCcw size={16} />
          </button>
        </div>
      </div>
      <div className="monitor-filters">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            pick({ q: search.trim() });
          }}
        >
          <input
            type="search"
            value={search}
            maxLength={120}
            onChange={(e) => {
              setSearch(e.target.value);
              if (!e.target.value) pick({ q: "" });
            }}
            aria-label="搜索调用"
            placeholder="搜索目标、密钥、模型或工具名"
          />
          <button aria-label="提交搜索">
            <Search size={16} />
          </button>
        </form>
        <select
          aria-label="调用来源"
          value={filters.source || ""}
          onChange={(e) => {
            const source = e.target.value;
            apply({
              source,
              q: filters.q || "",
              day: day || "",
              status: filters.status || "",
            });
          }}
        >
          <option value="">全部来源</option>
          <option>AI</option>
          <option>MCP</option>
        </select>
        <select
          aria-label="筛选密钥"
          value={filters.token || ""}
          onChange={(e) => pick({ token: e.target.value })}
        >
          <option value="">全部密钥</option>
          {[...options].map(([id, name]) => (
            <option key={id} value={id}>
              {name} · {id.slice(-6)}
            </option>
          ))}
        </select>
        <select
          aria-label="筛选操作"
          value={filters.operation || ""}
          onChange={(e) => pick({ operation: e.target.value })}
        >
          <option value="">全部操作</option>
          {[
            ...new Set([
              ...Object.keys(kindNames),
              ...Object.keys(operations),
              ...Object.keys(data?.Tools ?? {}),
              ...(filters.operation ? [filters.operation] : []),
            ]),
          ].map((k) => (
            <option key={k} value={k}>
              {label(k)}
            </option>
          ))}
        </select>
        <select
          aria-label="调用结果"
          value={filters.status || ""}
          onChange={(e) => pick({ status: e.target.value, failure: "" })}
        >
          <option value="">全部结果</option>
          <option value="ok">成功</option>
          <option value="failed">失败</option>
        </select>
        <a href="#call-records">查看记录 · {count.toLocaleString()} ↓</a>
        {Object.keys(filters).length > 0 && (
          <div className="monitor-chips">
            {Object.entries(filters).map(([k, v]) => (
              <button
                key={k}
                onClick={() => {
                  if (k === "q") setSearch("");
                  apply({ ...filters, [k]: "" });
                }}
              >
                {filterNames[k]} · {chip(k, v)} ×
              </button>
            ))}
            <button onClick={reset}>清除筛选</button>
          </div>
        )}
      </div>
      {result.error ? (
        <p role="alert">{message(result.error)}</p>
      ) : !data ? (
        <p className="empty">正在加载调用统计…</p>
      ) : (
        <div aria-busy={result.isPlaceholderData}>
          {data.Legacy > 0 && (
            <small>
              含 {data.Legacy} 次仅保留每日汇总的历史 AI
              调用，明细和时段不含这些记录。
            </small>
          )}
          <Charts
            tokens={
              Object.keys(filters).every(
                (k) =>
                  k === "day" || (k === "source" && filters.source === "MCP"),
              )
                ? keys.data?.tokens
                : undefined
            }
            data={data}
            dates={dates}
            pick={pick}
            label={label}
          />
          <section className="panel" id="call-records">
            <div className="row">
              <h2>调用记录 · {count.toLocaleString()}</h2>
              <a href="#monitor-start">返回图表 ↑</a>
            </div>
            <small>按时间倒序 · 点击密钥筛选，点击 MCP 记录查看变更详情</small>
            {data.Rows.length ? (
              <div className="activity-list" key={url}>
                <table aria-label="统一调用记录">
                  <thead>
                    <tr>
                      {[
                        "时间 (UTC)",
                        "来源",
                        "密钥 / 模型",
                        "操作 / 功能",
                        "目标 / Token",
                        "耗时",
                        "结果",
                      ].map((t) => (
                        <th key={t}>{t}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {data.Rows.map((r) => (
                      <tr
                        key={r.Source + r.ID}
                        className={r.Source === "MCP" ? "call-row" : undefined}
                        onClick={
                          r.Source === "MCP" ? () => inspect(r) : undefined
                        }
                      >
                        <td>
                          {new Date(r.Created * 1000)
                            .toISOString()
                            .slice(0, 19)
                            .replace("T", " ")}
                        </td>
                        <td>
                          <span
                            className={r.Source === "AI" ? "model-label" : ""}
                          >
                            {r.Source}
                          </span>
                        </td>
                        {r.Source === "MCP" ? (
                          <>
                            <td>
                              <button
                                className="key-filter"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  pick({ token: r.TokenID });
                                }}
                              >
                                {r.Name}
                                <small>{r.TokenID}</small>
                              </button>
                            </td>
                            <td>
                              <button
                                className="show-call"
                                aria-label={
                                  "查看详情 · " + operation(r.Operation)
                                }
                              >
                                {operation(r.Operation)} ↗
                              </button>
                              <small>{r.Operation}</small>
                            </td>
                            <td>
                              {r.TargetName || r.Target || "—"}
                              {r.TargetName && r.Target && (
                                <small className="target-id">{r.Target}</small>
                              )}
                            </td>
                          </>
                        ) : (
                          <>
                            <td>{r.Name}</td>
                            <td>{label(r.Operation)}</td>
                            <td>
                              {r.Tokens || r.InputTokens !== null
                                ? r.Tokens.toLocaleString() + " Token"
                                : "未上报"}
                              <small>
                                输入 {r.InputTokens ?? "—"} · 输出{" "}
                                {r.OutputTokens ?? "—"}
                              </small>
                            </td>
                          </>
                        )}
                        <td>
                          {r.DurationMS === null ? "—" : r.DurationMS + " ms"}
                        </td>
                        <td>
                          <span className={r.Success ? "ok" : "failed"}>
                            {r.Success ? "成功" : "失败"}
                          </span>
                          {!r.Success && (
                            <small className="failure-text">{r.Failure}</small>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="empty">暂无符合条件的调用记录</p>
            )}
            {(pages.length > 1 || data.Next) && (
              <footer>
                <button
                  disabled={pages.length === 1 || result.isFetching}
                  onClick={() => go(pages.slice(0, -1))}
                >
                  上一页
                </button>
                第 {pages.length} 页
                <button
                  disabled={!data.Next || result.isFetching}
                  onClick={() => go([...pages, data.Next])}
                >
                  下一页
                </button>
              </footer>
            )}
          </section>
        </div>
      )}
      {event && <CallDialog entry={event} close={() => inspect(undefined)} />}
    </div>
  );
}
function CallDialog({ entry, close }: { entry: Entry; close: () => void }) {
  const [full, setFull] = useState(false);
  const changes = useData<Change[] | null>(
    "/admin/mcp/calls/" + encodeURIComponent(entry.ID) + "/changes",
  );
  const readOnly = [
    "site",
    "dashboard",
    "articles",
    "article",
    "revisions",
    "terms",
    "comments",
    "friend_links",
    "files",
    "file",
    "references",
    "download",
    "list_builtin_pages",
    "list_pages",
    "get_page",
    "page_revisions",
    "preview_page",
    "summarize",
  ].includes(entry.Operation);
  const texts =
    changes.data?.filter((c) => c.Field === "正文" || c.Field === "页面源码") ??
    [];
  const metadata = changes.data?.filter((c) => !texts.includes(c)) ?? [];
  const Status = entry.Success ? CheckCircle2 : CircleX;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent
        className={"call-dialog sm:max-w-5xl" + (full ? " diff-full" : "")}
        showCloseButton={!full}
        onEscapeKeyDown={(e) => {
          if (full) {
            e.preventDefault();
            setFull(false);
          }
        }}
      >
        <div className="call-heading">
          <div className="call-icon">
            <GitCompareArrows size={21} />
          </div>
          <div>
            <DialogTitle>
              {operation(entry.Operation)}
              <span className={entry.Success ? "" : "error"}>
                <Status size={13} />
                {entry.Success ? "成功" : "失败"}
              </span>
            </DialogTitle>
            <DialogDescription>
              {entry.Operation} ·{" "}
              {new Date(entry.Created * 1000)
                .toISOString()
                .slice(0, 19)
                .replace("T", " ")}{" "}
              UTC
            </DialogDescription>
          </div>
        </div>
        <div className="call-body">
          <dl>
            <div>
              <dt>
                <Crosshair size={14} />
                操作目标
              </dt>
              <dd>
                {entry.TargetName || entry.Target || "—"}
                {entry.TargetName && <small>{entry.Target}</small>}
              </dd>
            </div>
            <div>
              <dt>
                <KeyRound size={14} />
                使用密钥
              </dt>
              <dd>
                {entry.Name}
                <small>{entry.TokenID}</small>
              </dd>
            </div>
          </dl>
          {!entry.Success && (
            <p className="call-error">
              失败原因 · {entry.Failure || "该历史记录未保存失败原因"}
            </p>
          )}
          {changes.error ? (
            <p role="alert">{message(changes.error)}</p>
          ) : changes.isPending ? (
            <p>正在读取详情…</p>
          ) : changes.data?.length ? (
            <>
              <h3>
                {entry.Operation.startsWith("batch_") ? "逐项结果" : "变更详情"}{" "}
                <span>{changes.data.length}</span>
              </h3>
              {texts.map((c) => (
                <CallDiff
                  key={c.Field}
                  change={c}
                  full={full}
                  setFull={setFull}
                  title={entry.TargetName || entry.Target}
                />
              ))}
              {metadata.length > 0 && (
                <div className="call-fields">
                  {metadata.map((c, i) => (
                    <div key={i} className="call-field">
                      <strong>{c.Field}</strong>
                      <div>
                        {c.Before && (
                          <>
                            <del aria-label="修改前">{c.Before}</del>
                            <ArrowRight size={14} />
                          </>
                        )}
                        <ins aria-label="修改后">{c.After || "已清空"}</ins>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : (
            entry.Success && (
              <p>
                {readOnly
                  ? "此操作未修改站点内容。"
                  : changes.data === null
                    ? "该历史记录未保存变更详情。"
                    : "未记录到字段变化。"}
              </p>
            )
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
