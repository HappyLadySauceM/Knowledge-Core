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
import { DailyPlot, AgentActivity } from "./call-details";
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
  return (
    <section className="panel">
      <div className="row">
        <h2>发布趋势</h2>
        <select
          aria-label="统计周期"
          value={days}
          onChange={(e) => {
            period(+e.target.value);
          }}
        >
          {[7, 30, 90].map((n) => (
            <option key={n} value={n}>
              近 {n} 天
            </option>
          ))}
        </select>
      </div>
      <DailyPlot
        key={days}
        days={days}
        end={new Date().getTime()}
        trend={trend}
        label="发布"
        unit="篇"
      />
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
        {d.pending_links > 0 && (
          <Link href="/admin/links" className="text-sm text-primary">
            {d.pending_links} 条友链待审核 ↗
          </Link>
        )}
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
        <AgentActivity />
      </div>
    </>
  );
}
