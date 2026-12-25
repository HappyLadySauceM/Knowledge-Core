"use client";
import { useState, useId } from "react";
import { Cable, Sparkles, RefreshCcw, ArrowUpRight } from "lucide-react";
import { SafeLink as Link } from "./providers";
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
import { message } from "@/lib/api/client";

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
type Usage = {
  Day: string;
  Kind: string;
  Calls: number;
  Tokens: number;
  Failures: number;
};
type Entry = {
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
export function AgentActivity() {
  const usage = useData<Usage[]>("/admin/ai/usage");
  const [event, inspect] = useState<Entry>();
  const logs = useData<Entry[]>("/admin/mcp/logs");
  const [days, period] = useState(30);
  const since = new Date(usage.dataUpdatedAt - (days - 1) * 86400000)
    .toISOString()
    .slice(0, 10);
  const rows = usage.data?.filter((row) => row.Day >= since) ?? [];
  const total = (key: "Calls" | "Tokens" | "Failures") =>
    rows.reduce((sum, row) => sum + row[key], 0).toLocaleString();
  return (
    <>
      <section className="panel activity">
        <div className="row">
          <h2>
            <Sparkles size={18} />
            AI 调用统计
          </h2>
          <div className="flex items-center gap-2">
            <Link href="/admin/calls" aria-label="AI 调用详情">
              详情 <ArrowUpRight size={14} />
            </Link>
            <select
              aria-label="AI 统计周期"
              value={days}
              onChange={(e) => period(Number(e.target.value))}
            >
              <option value={1}>今天</option>
              <option value={7}>近 7 天</option>
              <option value={30}>近 30 天</option>
            </select>
            <button
              aria-label="刷新 AI 统计"
              disabled={usage.isFetching}
              onClick={() => void usage.refetch()}
            >
              <RefreshCcw size={15} />
            </button>
          </div>
        </div>
        {usage.error ? (
          <p role="alert">{message(usage.error)}</p>
        ) : !usage.data ? (
          <p className="empty">正在加载…</p>
        ) : (
          <>
            <div className="usage-summary">
              {(
                [
                  ["调用次数", "Calls"],
                  ["Token 消耗", "Tokens"],
                  ["失败次数", "Failures"],
                ] as const
              ).map(([label, key]) => (
                <div key={key}>
                  <small>{label}</small>
                  <strong>{total(key)}</strong>
                </div>
              ))}
            </div>
            {rows.length ? (
              <>
                {" "}
                {days > 1 && (
                  <div className="compact-plot">
                    <DailyPlot
                      key={days}
                      days={days}
                      end={usage.dataUpdatedAt}
                      trend={daily(rows, "Calls")}
                      label="调用"
                      unit="次"
                    />
                  </div>
                )}
                <div className="activity-list">
                  <table aria-label="AI 调用明细">
                    <thead>
                      <tr>
                        <th>日期 (UTC)</th>
                        <th>功能</th>
                        <th>调用</th>
                        <th>Token</th>
                        <th>失败</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((r) => (
                        <tr key={r.Day + r.Kind}>
                          <td>{r.Day}</td>
                          <td>{kindNames[r.Kind] ?? r.Kind}</td>
                          <td>{r.Calls}</td>
                          <td>{r.Tokens.toLocaleString()}</td>
                          <td>{r.Failures}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </>
            ) : (
              <p className="empty">该时段暂无 AI 调用</p>
            )}
          </>
        )}
      </section>
      <section className="panel activity">
        <div className="row">
          <h2>
            <Cable size={18} />
            MCP 最近调用
          </h2>
          <div className="flex items-center gap-2">
            <Link href="/admin/calls/mcp" aria-label="MCP 调用详情">
              详情 <ArrowUpRight size={14} />
            </Link>
            <button
              aria-label="刷新调用记录"
              disabled={logs.isFetching}
              onClick={() => void logs.refetch()}
            >
              <RefreshCcw size={15} />
            </button>
          </div>
        </div>
        {logs.error ? (
          <p role="alert">{message(logs.error)}</p>
        ) : !logs.data?.length ? (
          <p className="empty">
            {logs.data ? "暂无 MCP 调用记录" : "正在加载…"}
          </p>
        ) : (
          <div className="activity-list mcp-history">
            {logs.data.map((l) => (
              <button
                type="button"
                key={l.ID}
                className="mcp-event w-full text-left"
                onClick={() => inspect(l)}
              >
                <span className="min-w-0">
                  <strong>
                    {operation(l.Operation)} · {l.Operation}
                  </strong>
                  <small>
                    密钥 {l.Name} · {l.TokenID.slice(0, 8)} ·{" "}
                    {new Date(l.Created * 1000).toLocaleString()}
                  </small>
                  {(l.TargetName || l.Target) && (
                    <small>目标 · {l.TargetName || l.Target}</small>
                  )}
                  {!l.Success && (
                    <small className="failed">
                      {l.Failure || "未记录失败原因"}
                    </small>
                  )}
                </span>
                <span className={l.Success ? "ok" : "failed"}>
                  {l.Success ? "成功" : "失败"}
                </span>
              </button>
            ))}
          </div>
        )}
      </section>
      {event && <CallDialog entry={event} close={() => inspect(undefined)} />}
    </>
  );
}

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
  return operations[name] ?? "调用工具";
}

type ModelCall = {
  ID: string;
  Created: number;
  Kind: string;
  Model: string;
  DurationMS: number;
  Tokens: number;
  Success: boolean;
};
type Count = Pick<Usage, "Day" | "Calls" | "Failures"> &
  Partial<Pick<Usage, "Tokens">>;
type Metric = "Calls" | "Failures" | "Tokens";
function daily(rows: Count[], metric: Metric) {
  const trend: Record<string, number> = {};
  for (const row of rows)
    trend[row.Day] = (trend[row.Day] ?? 0) + (row[metric] ?? 0);
  return trend;
}

export function CallDetails({ mcp }: { mcp: boolean }) {
  const [days, period] = useState(30);
  const [page, setPage] = useState(1);
  const [event, inspect] = useState<Entry>();
  const [token, filter] = useState("");
  const [metric, select] = useState<Metric>("Calls");
  const base = mcp ? "/admin/mcp" : "/admin/ai";
  const query = token ? "token_id=" + encodeURIComponent(token) : "";
  const usage = useData<Count[]>(base + "/usage" + (query ? "?" + query : ""));
  const calls = useData<{ Rows: (ModelCall | Entry)[]; More: boolean }>(
    base + "/calls?days=" + days + "&page=" + page + (query ? "&" + query : ""),
  );
  const since = new Date(usage.dataUpdatedAt - (days - 1) * 86400000)
    .toISOString()
    .slice(0, 10);
  const rows = usage.data?.filter((r) => r.Day >= since) ?? [];
  const total = (key: Metric) =>
    rows.reduce((sum, r) => sum + (r[key] ?? 0), 0);
  const count = total("Calls"),
    failures = total("Failures");
  const labels = {
    Calls: "调用次数",
    Tokens: "Token 消耗",
    Failures: "失败次数",
  };
  function choose(id: string) {
    filter(id);
    setPage(1);
  }
  return (
    <div className="call-details">
      <div className="row">
        <nav aria-label="调用类型">
          <Link aria-current={!mcp ? "page" : undefined} href="/admin/calls">
            <Sparkles size={16} />
            AI 调用
          </Link>
          <Link aria-current={mcp ? "page" : undefined} href="/admin/calls/mcp">
            <Cable size={16} />
            MCP 调用
          </Link>
        </nav>
        <div className="flex items-center gap-2">
          <select
            aria-label="调用统计周期"
            value={days}
            onChange={(e) => {
              period(+e.target.value);
              setPage(1);
            }}
          >
            {[7, 30, 90, 365].map((n) => (
              <option key={n} value={n}>
                近 {n} 天
              </option>
            ))}
          </select>
          <button
            aria-label="刷新调用详情"
            disabled={calls.isFetching || usage.isFetching}
            onClick={() => {
              void calls.refetch();
              void usage.refetch();
            }}
          >
            <RefreshCcw size={16} />
          </button>
        </div>
      </div>
      {token && (
        <button className="key-filter" onClick={() => choose("")}>
          密钥 ID · {token} × 清除筛选
        </button>
      )}
      <section className="panel">
        <div className="row">
          <h2>调用趋势</h2>
          <select
            aria-label="趋势指标"
            value={metric}
            onChange={(e) => select(e.target.value as Metric)}
          >
            <option value="Calls">调用次数</option>
            {!mcp && <option value="Tokens">Token 消耗</option>}
            <option value="Failures">失败次数</option>
          </select>
        </div>
        {usage.error ? (
          <p role="alert">{message(usage.error)}</p>
        ) : !usage.data ? (
          <p className="empty">正在加载…</p>
        ) : (
          <>
            <div className="usage-summary">
              <div>
                <small>调用次数</small>
                <strong>{count.toLocaleString()}</strong>
              </div>
              <div>
                <small>{mcp ? "成功率" : "Token 消耗"}</small>
                <strong>
                  {mcp
                    ? count
                      ? ((1 - failures / count) * 100).toFixed(1) + "%"
                      : "—"
                    : total("Tokens").toLocaleString()}
                </strong>
              </div>
              <div>
                <small>失败次数</small>
                <strong>{failures.toLocaleString()}</strong>
              </div>
            </div>
            <DailyPlot
              key={days}
              days={days}
              end={usage.dataUpdatedAt}
              trend={daily(rows, metric)}
              label={labels[metric]}
              unit={metric === "Tokens" ? "" : "次"}
            />
          </>
        )}
      </section>
      <section className="panel">
        <h2>{mcp ? "MCP" : "AI"} 调用记录</h2>
        <small>
          按 UTC 统计，保留最近 365 天。
          {mcp
            ? "点击记录查看详情，点击密钥筛选。"
            : "仅展示启用明细记录后已完成的调用，历史汇总仍计入趋势。"}
        </small>
        {calls.error ? (
          <p role="alert">{message(calls.error)}</p>
        ) : !calls.data ? (
          <p className="empty">正在加载…</p>
        ) : (
          <>
            {calls.data.Rows.length ? (
              <div className="activity-list">
                <table aria-label="逐次调用记录">
                  <thead>
                    <tr>
                      {[
                        "时间 (UTC)",
                        ...(mcp
                          ? ["密钥名称 / ID", "操作 / 工具", "目标名称 / ID"]
                          : ["功能", "模型", "Token", "耗时"]),
                        "结果",
                      ].map((v) => (
                        <th key={v}>{v}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {calls.data.Rows.map((r) => (
                      <tr
                        key={r.ID}
                        className={"TokenID" in r ? "call-row" : undefined}
                        onClick={"TokenID" in r ? () => inspect(r) : undefined}
                      >
                        <td>
                          {new Date(r.Created * 1000)
                            .toISOString()
                            .slice(0, 19)
                            .replace("T", " ")}
                        </td>
                        {"TokenID" in r ? (
                          <>
                            <td>
                              <button
                                className="key-filter"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  choose(r.TokenID);
                                }}
                              >
                                {r.Name}
                                <small>{r.TokenID}</small>
                              </button>
                            </td>
                            <td>
                              <button
                                className="show-call"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  inspect(r);
                                }}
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
                            <td>{kindNames[r.Kind] ?? r.Kind}</td>
                            <td>{r.Model}</td>
                            <td>{r.Tokens.toLocaleString()}</td>
                            <td>{r.DurationMS.toLocaleString()} ms</td>
                          </>
                        )}
                        <td>
                          <span className={r.Success ? "ok" : "failed"}>
                            {r.Success ? "成功" : "失败"}
                          </span>
                          {"TokenID" in r && !r.Success && (
                            <small className="failure-text">
                              {r.Failure || "未记录失败原因"}
                            </small>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="empty">该时段暂无调用明细</p>
            )}
            {(page > 1 || calls.data.More) && (
              <footer>
                <button disabled={page === 1} onClick={() => setPage(page - 1)}>
                  上一页
                </button>
                第 {page} 页
                <button
                  disabled={!calls.data.More}
                  onClick={() => setPage(page + 1)}
                >
                  下一页
                </button>
              </footer>
            )}
          </>
        )}
      </section>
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
