"use client";
import { useState } from "react";
import {
  ArrowUpRight,
  CheckCircle2,
  FilePenLine,
  Plus,
  Search,
  SlidersHorizontal,
} from "lucide-react";
import { WorkspaceShell } from "./workspace-shell";
import { SafeLink } from "./providers";
import { useDemo } from "./prototype-context";
import { EmptyState, Pagination, ScenarioState } from "./shared";
import { Button } from "./ui/button";
import { Badge } from "./ui/badge";
import { Input } from "./ui/input";

export function DocumentList() {
  const { state, store } = useDemo();
  const readable = state.documents.filter((a) => store.canReadDocument(a));
  const [query, setQuery] = useState(""),
    [filter, setFilter] = useState("all"),
    [category, setCategory] = useState("全部分类"),
    [page, setPage] = useState(1);
  const rows = readable.filter(
    (a) =>
      (filter === "all" ||
        (filter === "published"
          ? a.published_revision > 0
          : !a.published_revision)) &&
      (category === "全部分类" || category === a.category) &&
      `${a.title} ${a.tags.join(" ")}`.includes(query),
  );
  const categories = [...new Set(readable.map((a) => a.category))];
  return (
    <WorkspaceShell>
      <main className="mx-auto max-w-[1380px] px-4 py-7 sm:px-7 lg:px-9 lg:py-9">
        <div className="mb-8 flex items-start justify-between gap-3">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">
              文档工作区
            </h1>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              把想法写成草稿，与团队一起审阅和发布。
            </p>
          </div>
          <Button asChild className="shrink-0">
            <SafeLink href="/workspace/documents/new">
              <Plus className="size-4" />
              <span className="hidden sm:inline">新建文档</span>
              <span className="sm:hidden">新建</span>
            </SafeLink>
          </Button>
        </div>
        <div
          className="mb-5 flex flex-wrap items-center gap-1 border-b"
          aria-label="文档状态筛选"
        >
          {[
            ["all", "全部文档", readable.length],
            [
              "draft",
              "未发布",
              readable.filter((a) => !a.published_revision).length,
            ],
            [
              "published",
              "已发布",
              readable.filter((a) => a.published_revision).length,
            ],
          ].map(([value, label, count]) => (
            <button
              className={`flex h-11 items-center gap-2 border-b-2 px-3 text-sm ${filter === value ? "border-primary font-medium text-primary" : "border-transparent text-muted-foreground"}`}
              key={value}
              onClick={() => {
                setFilter(String(value));
                setPage(1);
              }}
            >
              {label}
              <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
                {count}
              </span>
            </button>
          ))}
        </div>
        <div className="mb-5 flex items-center justify-between gap-3">
          <div className="relative min-w-0 max-w-sm flex-1">
            <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
            <Input
              className="h-9 bg-card pl-9"
              aria-label="搜索工作区文档"
              placeholder="搜索标题或标签…"
              value={query}
              onChange={(event) => {
                setQuery(event.target.value);
                setPage(1);
              }}
            />
          </div>
          <label className="flex shrink-0 items-center gap-2 rounded-md border bg-card px-2.5 text-xs text-muted-foreground">
            <SlidersHorizontal className="size-3.5" />
            <select
              aria-label="文档分类"
              className="h-9 max-w-28 bg-transparent text-foreground"
              value={category}
              onChange={(event) => {
                setCategory(event.target.value);
                setPage(1);
              }}
            >
              <option>全部分类</option>
              {categories.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </label>
        </div>
        {["loading", "forbidden", "failure"].includes(state.scenario) ? (
          <ScenarioState
            scenario={state.scenario}
            onReset={() => store.setScenario("normal")}
          />
        ) : state.scenario === "empty" || !rows.length ? (
          <EmptyState
            title={query ? "没有找到这篇文档" : "开始你的第一篇文档"}
            description="草稿无需完美，从一个明确的问题开始。"
          >
            <Button asChild>
              <SafeLink href="/workspace/documents/new">
                <Plus className="size-4" />
                新建文档
              </SafeLink>
            </Button>
          </EmptyState>
        ) : (
          <>
            <div className="overflow-hidden rounded-xl border bg-card">
              <div className="hidden grid-cols-[minmax(0,1fr)_110px_130px_100px_32px] gap-4 border-b bg-muted/35 px-5 py-3 text-[11px] font-medium text-muted-foreground lg:grid">
                <span>文档</span>
                <span>分类</span>
                <span>发布状态</span>
                <span>草稿版本</span>
                <span />
              </div>
              {rows.slice((page - 1) * 8, page * 8).map((a) => (
                <SafeLink
                  key={a.id}
                  href={`/workspace/documents/${a.id}`}
                  className="group grid items-center gap-3 border-b px-4 py-4 last:border-0 hover:bg-muted/40 sm:px-5 lg:grid-cols-[minmax(0,1fr)_110px_130px_100px_32px] lg:gap-4"
                >
                  <div className="flex min-w-0 items-start gap-3">
                    <span className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-md border bg-background">
                      <FilePenLine className="size-4 text-muted-foreground" />
                    </span>
                    <div className="min-w-0">
                      <h2 className="truncate text-sm font-medium group-hover:text-primary">
                        {a.title}
                      </h2>
                      <p className="mt-1.5 truncate text-[11px] text-muted-foreground">
                        {a.tags.map((tag) => `#${tag}`).join("  ")}
                        <span className="ml-3">
                          {a.visibility === "private"
                            ? "仅作者和管理员"
                            : "组织成员可见"}
                        </span>
                      </p>
                    </div>
                  </div>
                  <span className="hidden text-xs text-muted-foreground lg:block">
                    {a.category}
                  </span>
                  <div className="flex items-center gap-4 pl-11 lg:pl-0">
                    <Badge
                      variant="secondary"
                      className={
                        a.published_revision
                          ? "bg-accent text-accent-foreground"
                          : ""
                      }
                    >
                      {a.published_revision ? (
                        <CheckCircle2 className="size-3" />
                      ) : (
                        <FilePenLine className="size-3" />
                      )}
                      {a.published_revision
                        ? `已发布 v${a.published_revision}`
                        : "未发布"}
                    </Badge>
                    <span className="text-[11px] text-muted-foreground lg:hidden">
                      草稿 v{a.revision}
                    </span>
                  </div>
                  <span className="hidden text-xs text-muted-foreground lg:block">
                    v{a.revision}
                    {a.published_revision &&
                    a.revision !== a.published_revision ? (
                      <span
                        className="ml-2 inline-block size-1.5 rounded-full bg-primary"
                        title="有未发布修改"
                      />
                    ) : null}
                  </span>
                  <ArrowUpRight className="hidden size-4 text-muted-foreground group-hover:text-primary lg:block" />
                </SafeLink>
              ))}
            </div>
            <Pagination page={page} total={rows.length} onChange={setPage} />
          </>
        )}
        <p className="mt-3 text-xs leading-6 text-muted-foreground">
          保存草稿不会改变线上文档。发布始终指向一个已保存的版本。
        </p>
      </main>
    </WorkspaceShell>
  );
}
