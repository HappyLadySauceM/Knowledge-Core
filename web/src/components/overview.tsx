"use client";
import { useState } from "react";
import {
  FileText,
  NotebookPen,
  MessageSquare,
  Images,
  ArrowUpRight,
  Plus,
  ChartColumn,
  ChartPie,
  History,
  MessageCircle,
  CheckCheck,
  CalendarDays,
  FolderOpen,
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
  const [days, period] = useState(30);
  const [index, hover] = useState<number>();
  const [today] = useState(() => Date.now());
  const dates = Array.from({ length: days }, (_, i) =>
    new Date(today - (days - 1 - i) * 86400000).toISOString().slice(0, 10),
  );
  const counts = dates.map((d) => trend[d] ?? 0);
  const peak = Math.max(...counts);
  const max = Math.max(2, Math.ceil(peak / 2) * 2);
  const current = index ?? days - 1;
  return (
    <section className="panel publishing">
      <div className="row">
        <h2>
          <ChartColumn />
          发布趋势
        </h2>
        <select
          aria-label="统计周期"
          value={days}
          onChange={(e) => {
            period(Number(e.target.value));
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
      <div className="publish-summary">
        <span>
          <strong>{counts.reduce((a, b) => a + b, 0)}</strong> 篇发布
        </span>
        <span>活跃 {counts.filter(Boolean).length} 天</span>
        <span>单日最高 {peak} 篇</span>
      </div>
      <div
        className="publish-plot"
        role="slider"
        tabIndex={0}
        aria-label="每日发布数量"
        aria-valuemin={1}
        aria-valuemax={days}
        aria-valuenow={current + 1}
        aria-valuetext={dates[current] + " 发布 " + counts[current] + " 篇"}
        onPointerLeave={() => hover(undefined)}
        onBlur={() => hover(undefined)}
        onKeyDown={(e) => {
          if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
            e.preventDefault();
            hover(
              Math.max(
                0,
                Math.min(days - 1, current + (e.key === "ArrowLeft" ? -1 : 1)),
              ),
            );
          }
        }}
      >
        <div className="publish-scale">
          {[max, max / 2, 0].map((v) => (
            <small key={v}>{v}</small>
          ))}
        </div>
        <div className="publish-bars">
          {dates.map((d, i) => (
            <div
              key={d}
              onPointerEnter={() => hover(i)}
              onPointerDown={() => hover(i)}
              data-active={i === current}
            >
              {counts[i] > 0 && (
                <i style={{ height: (counts[i] * 100) / max + "%" }} />
              )}
              {(i === 0 ||
                i === days - 1 ||
                (i % Math.ceil(days / 5) === 0 &&
                  days - 1 - i >= Math.ceil(days / 9))) && (
                <small>{d.slice(5)}</small>
              )}
            </div>
          ))}
          {index !== undefined ? (
            <span
              className="publish-tip"
              style={{
                left: `clamp(64px, ${((current + 0.5) * 100) / days}%, 100% - 64px)`,
              }}
            >
              {dates[current].slice(5)} · 发布 {counts[current]} 篇
            </span>
          ) : (
            !peak && (
              <span className="publish-none">这段时间还没有发布文章</span>
            )
          )}
        </div>
      </div>
    </section>
  );
}
function Landscape() {
  return (
    <svg
      className="landscape"
      aria-hidden="true"
      viewBox="0 0 760 140"
      preserveAspectRatio="xMaxYMid slice"
    >
      <circle cx="531" cy="50" r="28" fill="#f4b56c" />
      <path
        opacity=".14"
        d="M0 124 145 96 187 100 303 63 344 66 391 52 475 85 568 62 626 74 760 34V140H0Z"
      />
      <path
        opacity=".22"
        d="M0 134 247 107 319 87 342 90 417 71 466 65 529 87 609 57 636 54 701 25 760 48V140H0Z"
      />
      <path
        opacity=".37"
        d="M123 140 284 99 344 102 406 87 440 88 554 110 649 65 678 67 725 51 760 49V140Z"
      />
      <path
        opacity=".57"
        d="M270 140 Q398 86 467 102 T594 104 L685 81 724 74 760 56V140Z"
      />
      <path d="M426 140 Q554 112 601 115 L658 107 711 89 760 83V140Z" />
      <g
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        fill="none"
        opacity=".7"
      >
        <path d="M387 34q6 -1 10 4 2 -6 9 -7M417 23q5 0 7 3 2 -5 7 -5M434 40q4 0 6 3 2 -4 6 -5" />
      </g>
    </svg>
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
  const categories = new Map(
    terms.data
      ?.filter((t) => t.kind === "categories")
      .map((t) => [t.slug, t.name]),
  );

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
      <section className="desk-welcome">
        <Landscape />
        <div>
          <small>
            <CalendarDays size={14} />
            {new Date(stats.dataUpdatedAt).toLocaleDateString("zh-CN", {
              year: "numeric",
              month: "long",
              day: "numeric",
              weekday: "long",
            })}
          </small>
          <h1>内容概览</h1>
        </div>
        <NewPost />
        {d.pending_links > 0 && (
          <Link href="/admin/links" className="pending-links">
            {d.pending_links} 条友链待审核 ↗
          </Link>
        )}
      </section>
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
            <Icon className="stat-icon" />
            <div>
              {label}
              <strong>{n.toLocaleString()}</strong>
            </div>
            <ArrowUpRight size={16} />
          </Link>
        ))}
      </div>
      <div className="overview">
        <Trend trend={d.trend || {}} />
        <section className="panel">
          <div className="row">
            <h2>
              <ChartPie />
              分类分布
            </h2>
            <Link href="/admin/categories">
              管理分类 <ArrowUpRight size={15} />
            </Link>
          </div>
          <small>含草稿及未分类文章</small>
          <div className="distribution">
            <div
              className="ring"
              style={{
                background: stops
                  ? "conic-gradient(" + stops + ")"
                  : "var(--muted)",
              }}
            >
              <b>
                {total}
                <small>文章总数</small>
              </b>
            </div>
            <div className="grow">
              {!groups.length && <small>还没有文章</small>}
              {groups.map(([k, n], i) => (
                <div className="row" key={k}>
                  <i style={{ background: colors[i] }} />
                  <span className="grow">
                    {categories.get(k) || k || "未分类"}
                  </span>
                  <b>{n}</b>
                  <small>{total ? +((n * 100) / total).toFixed(1) : 0}%</small>
                </div>
              ))}
            </div>
          </div>
        </section>
        <section className="panel">
          <div className="row">
            <h2>
              <History />
              最近编辑
            </h2>
            <Link href="/admin/posts">
              查看全部 <ArrowUpRight size={15} />
            </Link>
          </div>
          {posts.data?.rows.map((a) => (
            <Link className="line" key={a.id} href={"/admin/posts/" + a.id}>
              <div className="recent-info">
                <span>{a.title}</span>
                <small>
                  {categories.get(a.category) || a.category || "未分类"} ·{" "}
                  {a.word_count.toLocaleString()} 字
                </small>
              </div>
              <StateBadge a={a} />
              <ArrowUpRight size={16} />
            </Link>
          ))}
          {posts.error
            ? message(posts.error)
            : posts.data &&
              !posts.data.rows.length && (
                <div className="overview-empty">
                  <FolderOpen />
                  <span>还没有文章</span>
                  <Link href="/admin/posts/new">创建第一篇文章 ↗</Link>
                </div>
              )}
        </section>
        <section className="panel">
          <div className="row">
            <h2>
              <MessageCircle />
              待审评论
            </h2>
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
            : !d.pending && (
                <div className="overview-empty">
                  <CheckCheck />
                  <span>没有待审核的评论</span>
                  <Link href="/admin/comments">查看全部评论 ↗</Link>
                </div>
              )}
        </section>
      </div>
    </>
  );
}
