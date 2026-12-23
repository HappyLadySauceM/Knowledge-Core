"use client";
import { useState } from "react";
import {
  FileText,
  NotebookPen,
  MessageSquare,
  Images,
  ArrowUpRight,
  Plus,
} from "lucide-react";
import { SafeLink as Link } from "./providers";
import type { Article, Comment } from "@/lib/api/types";
import { useData, useStats, useTerms } from "./desk-data";
import { message } from "@/lib/api/client";
export function NewPost() {
  return (
    <Link className="solid" href="/admin/posts/new">
      <Plus size={16} />
      写文章
    </Link>
  );
}
export function StateBadge({ a }: { a: Article }) {
  return (
    <span
      className={
        "stage " +
        (a.published_revision
          ? a.revision === a.published_revision
            ? "online"
            : "updated"
          : "")
      }
    >
      {!a.published_revision
        ? "草稿"
        : a.revision === a.published_revision
          ? "已发布"
          : "有更新"}
    </span>
  );
}
function Trend({ trend }: { trend: Record<string, number> }) {
  const [days, period] = useState(30),
    [idx, hover] = useState<number>();
  const today = new Date();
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
    <section className="panel">
      <div className="row">
        <h2>发布趋势</h2>
        <select
          aria-label="统计周期"
          value={days}
          onChange={(e) => {
            period(+e.target.value);
            hover(undefined);
          }}
        >
          {[7, 30, 90].map((n) => (
            <option key={n} value={n}>
              近 {n} 天
            </option>
          ))}
        </select>
      </div>
      <small>
        {dates[selected]} · 发布 {points[selected]} 篇 / 周期内共{" "}
        {points.reduce((a, b) => a + b, 0)} 篇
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
        aria-valuetext={dates[selected] + " 发布 " + points[selected] + " 篇"}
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
        aria-label="每日发布数量"
        onPointerLeave={() => hover(undefined)}
        onPointerMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          hover(
            Math.round(((e.clientX - rect.left) / rect.width) * (days - 1)),
          );
        }}
      >
        <defs>
          <linearGradient id="area" x2="0" y2="1">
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
        <polygon points={"6,165 " + line + " 594,165"} fill="url(#area)" />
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
    </section>
  );
}
export function Overview() {
  const stats = useStats(),
    terms = useTerms(),
    posts = useData<{ rows: Article[] }>("/admin/articles?page=1&limit=5"),
    comments = useData<{ rows: Comment[] }>(
      "/admin/comments?page=1&status=pending&limit=4",
    );
  const d = stats.data;
  if (!d) return stats.error ? message(stats.error) : "正在读取统计…";
  const groups = Object.entries(d.categories || {}).sort((a, b) => b[1] - a[1]);
  const total = groups.reduce((s, v) => s + v[1], 0);
  const colors = groups.map(
    (_, i) =>
      ["#0d9488", "#5686ed", "#9772df", "#efa63e", "#e76d87", "#31aec9"][i] ??
      `hsl(${(i * 137.5) % 360} 62% 53%)`,
  );
  const stops = groups
    .map(([, n], i) => {
      const from =
          (groups.slice(0, i).reduce((s, v) => s + v[1], 0) * 100) / total,
        start = from + (n * 100) / total;
      return colors[i] + " " + from + "% " + start + "%";
    })
    .join(",");
  return (
    <>
      <div className="row">
        <div>
          <h1>控制台</h1>
          <small>内容概览与近期动态</small>
        </div>
        <NewPost />
      </div>
      <div className="stats">
        {(
          [
            ["已发布", d.published, FileText, "posts?status=published"],
            ["草稿箱", d.drafts, NotebookPen, "posts?status=draft"],
            ["待审评论", d.pending, MessageSquare, "comments"],
            ["媒体文件", d.media, Images, "media"],
          ] as const
        ).map(([label, n, Icon, path]) => (
          <Link className="panel" href={"/admin/" + path} key={label}>
            <div className="row">
              {label}
              <Icon size={18} />
            </div>
            <strong>{n}</strong>
          </Link>
        ))}
      </div>
      <div className="overview">
        <Trend trend={d.trend || {}} />
        <section className="panel">
          <h2>分类分布</h2>
          <small>包含草稿和未分类文章</small>
          <div className="distribution">
            <div
              className="ring"
              style={{
                background: stops
                  ? "conic-gradient(" + stops + ")"
                  : "var(--muted)",
              }}
            >
              <b>{total}</b>
            </div>
            <div className="grow">
              {groups.map(([k, n], i) => (
                <div className="row" key={k}>
                  <i style={{ background: colors[i] }} />
                  <span className="grow">
                    {terms.data?.find(
                      (t) => t.kind === "categories" && t.slug === k,
                    )?.name ||
                      k ||
                      "未分类"}
                  </span>
                  {n}
                </div>
              ))}
            </div>
          </div>
        </section>
        <section className="panel">
          <div className="row">
            <h2>最近编辑</h2>
            <Link href="/admin/posts">
              查看全部 <ArrowUpRight size={15} />
            </Link>
          </div>
          {posts.data?.rows.map((a) => (
            <Link className="line" key={a.id} href={"/admin/posts/" + a.id}>
              <span className="grow">{a.title}</span>
              <StateBadge a={a} />
              <ArrowUpRight size={16} />
            </Link>
          ))}
          {posts.error
            ? message(posts.error)
            : !posts.data?.rows.length && <p className="empty">还没有文章</p>}
        </section>
        <section className="panel">
          <div className="row">
            <h2>待审评论</h2>
            <Link href="/admin/comments">
              去审核 <ArrowUpRight size={15} />
            </Link>
          </div>
          {comments.data?.rows.map((v) => (
            <div key={v.id} className="line">
              <i className="monogram">{v.nickname[0]}</i>
              <div className="min-w-0 flex-1">
                {v.nickname}
                <small className="truncate">{v.body}</small>
              </div>
            </div>
          ))}
          {comments.error
            ? message(comments.error)
            : !d.pending && <p className="empty">没有待审核的评论</p>}
        </section>
      </div>
    </>
  );
}
