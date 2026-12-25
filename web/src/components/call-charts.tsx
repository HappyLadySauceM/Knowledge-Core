"use client";

import { useState, useEffect, useId } from "react";
import {
  Sparkles,
  Cable,
  Coins,
  KeyRound,
  Timer,
  CheckCircle2,
  Activity,
  ChartPie,
  GitCompareArrows,
  Clock3,
  Flame,
} from "lucide-react";

type Totals = {
  AI: number;
  MCP: number;
  Tokens: number;
  Reported: number;
  Active: number;
  Failures: number;
  Measured: number;
  TimeMS: number;
};
type Daily = Totals & { Input: number; Output: number; Split: number };
type Counts = Record<string, number>;
export type Report = {
  Current: Totals;
  Previous: Totals;
  Comparable: boolean;
  Days: Record<string, Daily>;
  Hours: number[];
  Keys: Record<
    string,
    { Name: string; Calls: number; Failures: number; Last: number }
  >;
  Groups: Counts;
  Tools: Counts;
  Kinds: Counts;
  Failures: Counts;
  Latency: Counts;
  Impact: Counts;
  Articles: Record<string, { Name: string; Edits: number }>;
  Added: number;
  Removed: number;
  Compared: number;
  Legacy: number;
  Unclassified: number;
  P95: number;
  P99: number;
};
export type Select = (filters: Record<string, string>) => void;
export const impacts: Record<string, string> = {
  create: "新增文章",
  edit: "修改文章",
  publish: "发布文章",
  unpublish: "撤回文章",
  delete_article: "删除文章",
  page: "编辑页面",
  upload: "上传附件",
  lines: "正文与源码变更",
  sensitive: "敏感操作",
};
const colors = [
  "#109888",
  "#6776ed",
  "#f4a143",
  "#ea6479",
  "#35aed2",
  "#9a75db",
  "#83be4b",
  "#db779f",
  "#8c9aac",
];
const empty: Daily = {
  AI: 0,
  MCP: 0,
  Tokens: 0,
  Reported: 0,
  Active: 0,
  Failures: 0,
  Measured: 0,
  TimeMS: 0,
  Input: 0,
  Output: 0,
  Split: 0,
};
const rate = (v: Totals) =>
  v.AI + v.MCP ? 100 * (1 - v.Failures / (v.AI + v.MCP)) : null;
const latency = (v: Totals) => (v.Measured ? v.TimeMS / v.Measured : null);
const num = (n: number) =>
  n.toLocaleString("zh-CN", { maximumFractionDigits: 1 });
function Animated({ value }: { value: number }) {
  const [amount, set] = useState(value);
  useEffect(() => {
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) {
      return;
    }
    const start = performance.now();
    let frame = requestAnimationFrame(function update(now) {
      const t = Math.min(1, (now - start) / 420);
      set(t === 1 ? value : Math.round(value * (1 - (1 - t) ** 3)));
      if (t < 1) frame = requestAnimationFrame(update);
    });
    return () => cancelAnimationFrame(frame);
  }, [value]);
  return <>{num(amount)}</>;
}
function path(values: number[], max: number, w = 600, h = 180) {
  return values
    .map(
      (n, i) =>
        `${i ? "L" : "M"}${values.length === 1 ? w / 2 : (i * w) / (values.length - 1)},${h - (n * h) / max}`,
    )
    .join(" ");
}
function Summary({
  keyTotal,
  data,
  days,
  pick,
}: {
  data: Report;
  keyTotal?: number;
  days: Daily[];
  pick: Select;
}) {
  const cards: {
    title: string;
    icon: typeof Activity;
    get: (d: Totals) => number | null;
    filter: Record<string, string>;
    unit?: string;
  }[] = [
    {
      title: "AI 调用",
      icon: Sparkles,
      get: (d) => d.AI,
      filter: { source: "AI" },
    },
    {
      title: "Token 消耗",
      icon: Coins,
      get: (d) => (d.AI && !d.Reported ? null : d.Tokens),
      filter: { source: "AI" },
    },
    {
      title: "MCP 调用",
      icon: Cable,
      get: (d) => d.MCP,
      filter: { source: "MCP" },
    },
    {
      title: "活跃密钥",
      icon: KeyRound,
      get: (d) => d.Active,
      filter: { source: "MCP" },
    },
    {
      title: "调用成功率",
      icon: CheckCircle2,
      get: rate,
      unit: "%",
      filter: { status: "ok" },
    },
    {
      title: "平均响应",
      icon: Timer,
      get: latency,
      unit: " ms",
      filter: { latency: "measured" },
    },
  ];
  return (
    <div className="monitor-summary">
      {cards.map(({ title, icon: Icon, get, unit, filter }) => {
        const current = get(data.Current),
          previous = get(data.Previous),
          values = days.map((d) => get(d) ?? 0);
        const delta =
          previous && current !== null ? (current / previous - 1) * 100 : 0;
        return (
          <button
            className="panel"
            key={title}
            onClick={() => pick(filter)}
            title={title + " · 筛选相关调用"}
          >
            <span>
              <Icon size={16} />
              {title}
            </span>
            <strong>
              {current === null ? (
                "—"
              ) : (
                <>
                  <Animated key={current} value={current} />
                  {unit}
                  {Icon === KeyRound && keyTotal !== undefined && (
                    <small> / {keyTotal}</small>
                  )}
                </>
              )}
            </strong>
            <small>
              {!data.Comparable || previous === null || current === null
                ? "暂无环比"
                : previous === 0
                  ? current
                    ? "上期为 0"
                    : "环比持平"
                  : Math.abs(delta) < 0.05
                    ? "环比持平"
                    : `环比 ${delta > 0 ? "↑" : "↓"} ${num(Math.abs(delta))}%`}
            </small>
            <svg
              viewBox="0 -2 100 33"
              preserveAspectRatio="none"
              aria-hidden="true"
            >
              <path d={path(values, Math.max(1, ...values), 100, 28)} />
            </svg>
          </button>
        );
      })}
    </div>
  );
}

type Series = { dates: string[]; days: Daily[]; pick: Select };
function Trend({ dates, days, pick }: Series) {
  const [hover, set] = useState<number>();
  const id = useId(),
    i = Math.min(hover ?? days.length - 1, days.length - 1);
  const max = Math.max(1, ...days.map((d) => Math.max(d.AI, d.MCP)));
  const x = days.length === 1 ? 300 : (600 * i) / (days.length - 1);
  function point(
    e: React.PointerEvent<SVGSVGElement> | React.MouseEvent<SVGSVGElement>,
  ) {
    const rect = e.currentTarget.getBoundingClientRect();
    return Math.max(
      0,
      Math.min(
        days.length - 1,
        Math.round(((e.clientX - rect.left) / rect.width) * (days.length - 1)),
      ),
    );
  }
  return (
    <section className="panel trend-panel">
      <div className="row">
        <h2>
          <Activity size={17} />
          调用趋势
        </h2>
        <div className="monitor-legend">
          {(["AI", "MCP"] as const).map((source) => (
            <button key={source} onClick={() => pick({ source })}>
              <i
                style={{ background: source === "AI" ? colors[1] : colors[0] }}
              />
              {source} {num(days[i][source])}
            </button>
          ))}
        </div>
      </div>
      <small>
        {dates[i]} · 共 {num(days[i].AI + days[i].MCP)} 次，失败{" "}
        {num(days[i].Failures)} 次
      </small>
      <div className="trend-box">
        <div className="trend-axis">
          {[max, Math.round(max / 2), 0].map((n, j) => (
            <small key={j}>{j === 1 && max === 1 ? "" : num(n)}</small>
          ))}
        </div>
        <svg
          viewBox="0 0 600 180"
          preserveAspectRatio="none"
          tabIndex={0}
          role="slider"
          aria-label="AI 与 MCP 每日调用次数，回车筛选日期"
          aria-valuemin={1}
          aria-valuemax={days.length}
          aria-valuenow={i + 1}
          aria-valuetext={
            dates[i] + " AI " + days[i].AI + " MCP " + days[i].MCP
          }
          onPointerMove={(e) => set(point(e))}
          onPointerLeave={() => set(undefined)}
          onClick={(e) => pick({ day: dates[point(e)] })}
          onKeyDown={(e) => {
            if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
              e.preventDefault();
              set(
                Math.min(
                  days.length - 1,
                  Math.max(0, i + (e.key === "ArrowRight" ? 1 : -1)),
                ),
              );
            }
            if (e.key === "Enter") pick({ day: dates[i] });
          }}
        >
          {[0, 90, 180].map((y) => (
            <path
              key={y}
              d={`M0 ${y} H600`}
              stroke="var(--border)"
              strokeDasharray="4 5"
            />
          ))}
          {(["AI", "MCP"] as const).map((key, index) => {
            const line = path(
                days.map((d) => d[key]),
                max,
              ),
              color = colors[1 - index];
            return (
              <g key={key}>
                <defs>
                  <linearGradient id={id + key} x2="0" y2="1">
                    <stop stopColor={color} stopOpacity=".24" />
                    <stop offset="1" stopColor={color} stopOpacity=".01" />
                  </linearGradient>
                </defs>
                {days.length > 1 && (
                  <path
                    d={line + " L600 180 H0 Z"}
                    fill={`url(#${id + key})`}
                  />
                )}
                <path
                  className="monitor-line"
                  d={line}
                  pathLength={1}
                  stroke={color}
                  fill="none"
                  strokeWidth="2.5"
                  vectorEffect="non-scaling-stroke"
                />
                <circle
                  cx={x}
                  cy={180 - (days[i][key] * 180) / max}
                  r="4"
                  fill={color}
                  stroke="var(--card)"
                  strokeWidth={2}
                />
              </g>
            );
          })}
          <path
            d={`M${x} 0 V180`}
            stroke="var(--muted-foreground)"
            strokeDasharray="3 5"
          />
        </svg>
      </div>
      <div className="monitor-ticks">
        {dates
          .filter(
            (_, j) =>
              j === dates.length - 1 ||
              (j % Math.ceil(dates.length / 5) === 0 &&
                j < dates.length - 1 - Math.floor(dates.length / 10)),
          )
          .map((d) => (
            <small key={d}>{d.slice(5)}</small>
          ))}
      </div>
    </section>
  );
}
const sorted = (groups: Counts) =>
  Object.entries(groups).sort((a, b) => b[1] - a[1]);
function Pie({ groups, pick }: { groups: Counts; pick: Select }) {
  const [focus, set] = useState("");
  const rows = sorted(groups),
    total = rows.reduce((a, [, n]) => a + n, 0);
  const active = groups[focus] ? focus : "";
  return (
    <section className="panel monitor-donut" aria-label="MCP 调用类型分布">
      <h2>
        <ChartPie size={17} />
        MCP 调用类型分布
      </h2>
      {!total ? (
        <NoData />
      ) : (
        <div className="monitor-pie">
          <div>
            <svg
              viewBox="0 0 120 120"
              role="img"
              aria-label={`共 ${total} 次 MCP 调用`}
            >
              {rows.map(([k, n], i) => {
                const start =
                  (rows.slice(0, i).reduce((sum, [, v]) => sum + v, 0) * 100) /
                  total;
                return (
                  <circle
                    key={k}
                    cx="60"
                    cy="60"
                    r="49"
                    pathLength="100"
                    fill="none"
                    stroke={colors[i]}
                    strokeWidth={active === k ? 19 : 15}
                    opacity={active && active !== k ? 0.45 : 1}
                    strokeDasharray={`${(100 * n) / total} 100`}
                    strokeDashoffset={-start}
                    transform="rotate(-90 60 60)"
                    onPointerEnter={() => set(k)}
                    onPointerLeave={() => set("")}
                    onClick={() => pick({ group: k })}
                  />
                );
              })}
            </svg>
            <span>
              <strong>{num(groups[active] || total)}</strong>
              <small>{active || "总调用"}</small>
            </span>
          </div>
          <ul>
            {rows.map(([k, n], i) => (
              <li key={k}>
                <button
                  onFocus={() => set(k)}
                  onBlur={() => set("")}
                  onPointerEnter={() => set(k)}
                  onPointerLeave={() => set("")}
                  onClick={() => pick({ group: k })}
                >
                  <i style={{ background: colors[i] }} />
                  {k}
                  <b>{num(n)}</b>
                  <small>{num((100 * n) / total)}%</small>
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
function NoData() {
  return <p className="monitor-empty">暂无数据</p>;
}
function Bars({
  items,
  select,
}: {
  items: { key: string; name: string; n: number; detail?: string }[];
  select: (k: string) => void;
}) {
  const max = Math.max(1, ...items.map((v) => v.n));
  return !items.length ? (
    <NoData />
  ) : (
    <div className="monitor-bars">
      {items.map(({ name, n, key, detail }) => (
        <button
          key={key}
          onClick={() => select(key)}
          title={name + " · " + key}
        >
          <span>{name}</span>
          <b>{num(n)} 次</b>
          <i>
            <em style={{ width: (n * 100) / max + "%" }} />
          </i>
          {detail && <small>{detail}</small>}
        </button>
      ))}
    </div>
  );
}
function Columns({ dates, days, pick }: Series) {
  const max = Math.max(1, ...days.map((d) => d.Tokens)),
    split = days.reduce((a, d) => a + d.Split, 0);
  const input = days.reduce((a, d) => a + d.Input, 0),
    output = days.reduce((a, d) => a + d.Output, 0);
  return (
    <section className="panel monitor-tokens">
      <h2>
        <Coins size={17} />
        AI Token 消耗
      </h2>
      <div className="monitor-legend">
        <span>
          <i style={{ background: colors[1] }} />
          输入 {split ? num(input) : "—"}
        </span>
        <span>
          <i style={{ background: colors[0] }} />
          输出 {split ? num(output) : "—"}
        </span>
        <span>
          <i style={{ background: colors[8] }} />
          未拆分 {num(days.reduce((s, d) => s + d.Tokens, 0) - input - output)}
        </span>
      </div>
      {days.some((d) => d.AI > d.Reported) && (
        <small>仅统计服务商已上报的 Token</small>
      )}
      <div className="monitor-columns">
        {days.map((d, i) => (
          <button
            key={dates[i]}
            title={
              dates[i] +
              " · " +
              d.Tokens +
              " Token" +
              (d.Split ? " · 输入 " + d.Input + " · 输出 " + d.Output : "")
            }
            aria-label={dates[i] + " 消耗 " + d.Tokens + " Token"}
            onClick={() => pick({ day: dates[i], source: "AI" })}
          >
            {[
              d.Input,
              d.Output,
              Math.max(0, d.Tokens - d.Input - d.Output),
            ].map((n, j) => (
              <i
                key={j}
                style={{
                  height: (n * 100) / max + "%",
                  background: colors[[1, 0, 8][j]],
                }}
              />
            ))}
          </button>
        ))}
      </div>
      <div className="monitor-ticks">
        <small>{dates[0]}</small>
        <small>{dates.at(-1)}</small>
      </div>
    </section>
  );
}
function Calendar({ dates, days, pick }: Series) {
  const short = dates.length <= 35;
  const max = Math.max(1, ...days.map((d) => d.AI + d.MCP)),
    offset = (new Date(dates[0]).getUTCDay() + 6) % 7;
  return (
    <section className="panel monitor-calendar">
      <div className="row">
        <h2>
          <Flame size={17} />
          调用活跃度
        </h2>
        <small>
          {dates[0]} — {dates.at(-1)}
        </small>
      </div>
      <div className="heat-wrap">
        <div
          className="heat-grid"
          style={{
            gridTemplateColumns: short
              ? "repeat(7,minmax(0,1fr))"
              : `repeat(${Math.ceil((dates.length + offset) / 7)},minmax(10px,1fr))`,
          }}
        >
          {short &&
            Array.from("一二三四五六日").map((k) => (
              <small key={k}>周{k}</small>
            ))}
          {dates.map((date, i) => {
            const n = days[i].AI + days[i].MCP;
            const label = date + " · " + n + " 次";
            return (
              <button
                key={date}
                title={label}
                aria-label={label}
                onClick={() => pick({ day: date })}
                style={{
                  gridRow: short
                    ? 2 + Math.floor((i + offset) / 7)
                    : 1 + ((i + offset) % 7),
                  gridColumn: short
                    ? 1 + ((i + offset) % 7)
                    : 1 + Math.floor((i + offset) / 7),
                  color:
                    n && n / max > 0.3
                      ? "var(--primary-foreground)"
                      : "var(--muted-foreground)",
                  background: n
                    ? `color-mix(in srgb,var(--primary) ${20 + 80 * Math.sqrt(n / max)}%,var(--muted))`
                    : "var(--muted)",
                }}
              >
                {short && date.slice(8)}
              </button>
            );
          })}
        </div>
      </div>
      <small>{!short && "每列一周，周一至周日 · "}颜色越深，调用越多</small>
    </section>
  );
}
export function Charts({
  data,
  dates,
  pick,
  label,
  tokens,
}: {
  tokens?: { ID: string; Name: string; LastUsed: number }[];
  data: Report;
  dates: string[];
  pick: Select;
  label: (k: string) => string;
}) {
  const days = dates.map((d) => data.Days[d] ?? empty),
    series = { days, dates, pick };
  const keys = Object.entries(data.Keys).sort(
    (a, b) => b[1].Calls - a[1].Calls,
  );
  const idle = tokens?.filter((t) => !data.Keys[t.ID]);
  const articles = Object.entries(data.Articles)
    .sort((a, b) => b[1].Edits - a[1].Edits)
    .slice(0, 5);
  const peak = Math.max(1, ...data.Hours);
  return (
    <>
      <Summary
        keyTotal={idle ? keys.length + idle.length : undefined}
        data={data}
        days={days}
        pick={pick}
      />
      <div className="monitor-pair main-trend">
        <Trend {...series} />
        <Pie groups={data.Groups} pick={pick} />
      </div>
      <div className="monitor-pair">
        <section className="panel">
          <h2>
            <KeyRound size={17} />
            MCP 密钥调用排行
          </h2>
          {idle && (
            <small>
              本期活跃 {keys.length} 个（含历史密钥） · 本期未调用 {idle.length}{" "}
              个
            </small>
          )}
          <Bars
            items={[
              ...keys.map(([key, v]) => ({
                key,
                name: v.Name + " · " + key.slice(-6),
                n: v.Calls,
                detail: `成功率 ${num((1 - v.Failures / v.Calls) * 100)}% · 最后调用 ${new Date(v.Last * 1000).toISOString().slice(0, 16).replace("T", " ")}`,
              })),
              ...(idle ?? []).map((t) => ({
                key: t.ID,
                name: t.Name + " · " + t.ID.slice(-6),
                n: 0,
                detail: t.LastUsed
                  ? "最后使用 " +
                    new Date(t.LastUsed * 1000)
                      .toISOString()
                      .slice(0, 16)
                      .replace("T", " ")
                  : "从未使用",
              })),
            ]}
            select={(token) => pick({ token })}
          />
        </section>
        <Columns {...series} />
      </div>
      <div className="monitor-pair">
        <Calendar {...series} />
        <section className="panel">
          <h2>
            <Clock3 size={17} />
            时段分布 · UTC
          </h2>
          <div className="monitor-columns">
            {data.Hours.map((n, i) => (
              <button
                key={i}
                title={i + " 时 · " + n + " 次"}
                aria-label={i + " 时 " + n + " 次"}
                onClick={() => pick({ hour: String(i) })}
              >
                <i style={{ height: (n * 100) / peak + "%" }} />
              </button>
            ))}
          </div>
          <div className="monitor-ticks">
            {["00", "06", "12", "18", "23"].map((h) => (
              <small key={h}>{h}:00</small>
            ))}
          </div>
        </section>
      </div>
      <section className="panel impact-panel">
        <div className="row">
          <h2>
            <GitCompareArrows size={17} />
            MCP 内容变更
          </h2>
          <button onClick={() => pick({ impact: "sensitive" })}>
            敏感操作 · {data.Impact.sensitive || 0} 次 ↗
          </button>
        </div>
        <div className="impact-counts">
          {Object.entries(impacts)
            .filter(([k]) => k !== "sensitive" && k !== "lines")
            .map(([k, v]) => (
              <button key={k} onClick={() => pick({ impact: k })}>
                <small>{v}</small>
                <strong>{data.Impact[k] ?? 0}</strong>
              </button>
            ))}
          <button onClick={() => pick({ impact: "lines" })}>
            <small>正文与源码 · 行</small>
            <strong>
              {data.Compared ? (
                <>
                  <ins>+{num(data.Added)}</ins> <del>−{num(data.Removed)}</del>
                </>
              ) : (
                "—"
              )}
            </strong>
          </button>
        </div>
        <small>
          按成功操作计数 · {data.Compared} 份完整文本差异
          {data.Unclassified > 0 &&
            ` · ${data.Unclassified} 条旧记录无法区分新建、修改或上传阶段`}
        </small>
      </section>
      <div className="monitor-trio">
        <section className="panel">
          <h2>高频修改文章 · TOP 5</h2>
          <Bars
            items={articles.map(([key, v]) => ({
              key,
              name: v.Name || key,
              n: v.Edits,
            }))}
            select={(target) => pick({ target, impact: "edit" })}
          />
        </section>
        {(
          [
            ["MCP 高频工具", data.Tools, "MCP"],
            ["AI 功能分布", data.Kinds, "AI"],
          ] as const
        ).map(([title, counts, source]) => (
          <section className="panel" key={title}>
            <h2>{title}</h2>
            <Bars
              items={sorted(counts).map(([key, n]) => ({
                key,
                n,
                name: label(key),
              }))}
              select={(operation) => pick({ source, operation })}
            />
          </section>
        ))}
      </div>
      <div className="monitor-pair">
        <section className="panel monitor-failures">
          <div className="row">
            <h2>失败原因</h2>
            <button onClick={() => pick({ status: "failed" })}>
              全部失败 · {data.Current.Failures} ↗
            </button>
          </div>
          <Bars
            items={sorted(data.Failures).map(([key, n]) => ({
              key,
              name: key,
              n,
            }))}
            select={(failure) => pick({ failure })}
          />
        </section>
        <section className="panel">
          <div className="row">
            <h2>响应耗时分布</h2>
            <small>
              {data.Current.Measured
                ? `P95 ${data.P95} ms · P99 ${data.P99} ms · ${data.Current.Measured} 次采样`
                : "暂无采样"}
            </small>
          </div>
          <Bars
            items={["<100 ms", "100–499 ms", "500–999 ms", "1–3 s", "≥3 s"]
              .filter((k) => data.Latency[k])
              .map((key) => ({
                key,
                name: key,
                n: data.Latency[key],
              }))}
            select={(latency) => pick({ latency })}
          />
        </section>
      </div>
    </>
  );
}
