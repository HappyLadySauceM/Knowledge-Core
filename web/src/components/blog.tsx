"use client";
import { useMemo, useState } from "react";
import {
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  Search,
  Tag,
} from "lucide-react";
import { ThemeToggle } from "./theme-toggle";
import { SafeLink, useDemo } from "./providers";
import { EmptyState, Pagination, ScenarioState } from "./shared";
import { Markdown, headings } from "./markdown";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Badge } from "./ui/badge";
import Image from "next/image";
import { assetVersion } from "@/lib/demo/assets";
import type { Document } from "@/lib/demo/types";

function BlogHeader() {
  const { state } = useDemo(),
    logo = state.assets.find(
      (a) => a.id === state.site.logo && a.visibility === "public",
    );
  return (
    <header className="sticky top-0 z-30 h-16 border-b bg-card/95 backdrop-blur-sm">
      <div className="mx-auto flex h-full max-w-6xl items-center justify-between gap-3 px-5 sm:px-8">
        <SafeLink href="/" aria-label="Knowledge Core 知识库首页">
          <span className="flex items-center gap-2">
            {logo &&
            assetVersion(logo, state.site.logoRevision ?? undefined)
              ?.preview ? (
              <Image
                unoptimized
                src={
                  assetVersion(logo, state.site.logoRevision ?? undefined)!
                    .preview!
                }
                alt="站点 Logo"
                width={32}
                height={32}
                className="size-8 rounded-md object-cover"
              />
            ) : null}
            <span className="font-semibold">{state.site.title}</span>
          </span>
        </SafeLink>
        <nav
          aria-label="知识库导航"
          className="flex items-center gap-1 sm:gap-4"
        >
          <SafeLink
            href="/"
            className="hidden text-sm text-muted-foreground hover:text-foreground sm:block"
          >
            文档
          </SafeLink>
          <ThemeToggle />
          <Button asChild variant="outline" size="sm">
            <SafeLink href="/workspace/documents">
              创作空间
              <ArrowUpRight className="size-3.5" />
            </SafeLink>
          </Button>
        </nav>
      </div>
    </header>
  );
}
function BlogFooter() {
  const { state } = useDemo();
  return (
    <footer className="mt-16 border-t">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-6 py-7 text-xs text-muted-foreground">
        <span>{state.site.title} · 组织中的共同创作</span>
        <span>从一个想法开始，留下有价值的记录。</span>
      </div>
    </footer>
  );
}
function excerpt(document: Document) {
  return (
    document.body
      .split("\n")
      .find((line) => line.trim() && !line.startsWith("#")) ?? ""
  );
}

export function BlogHome() {
  const { state, store } = useDemo();
  const site = state.site;
  const [query, setQuery] = useState(""),
    [category, setCategory] = useState("全部"),
    [page, setPage] = useState(1);
  const published = Object.values(state.published);
  const categories = ["全部", ...new Set(published.map((a) => a.category))];
  const filtered = published.filter(
    (a) =>
      (category === "全部" || a.category === category) &&
      `${a.title} ${a.body} ${a.category} ${a.tags.join(" ")}`
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  const featured = published[0];
  return (
    <div className="public-site">
      <BlogHeader />
      <main className="mx-auto max-w-6xl px-5 sm:px-8">
        <section className="grid gap-10 py-12 sm:py-16 lg:grid-cols-[1.25fr_1fr] lg:items-center lg:gap-16">
          <div>
            <div className="mb-6 flex items-center gap-2 text-xs font-semibold tracking-[.16em] text-primary">
              <span className="size-1.5 rounded-full bg-primary" />
              KNOWLEDGE LAB
            </div>
            <h1 className="max-w-xl text-[clamp(2rem,4vw,3.15rem)] font-semibold leading-[1.28] tracking-tight">
              {site.title === "Knowledge Lab"
                ? "把值得留下的想法，"
                : site.title}
              <br />
              <span className="text-muted-foreground">写成下一篇好文档。</span>
            </h1>
            <p className="mt-6 max-w-md text-base leading-8 text-muted-foreground">
              {site.description}
            </p>
            <a
              href="#documents"
              className="mt-7 inline-flex items-center gap-2 text-sm font-medium"
            >
              浏览所有文档
              <ArrowDown className="size-4" />
            </a>
          </div>
          {featured && (
            <SafeLink
              href={`/docs/${featured.slug}`}
              className="group relative overflow-hidden rounded-2xl border bg-card p-7 shadow-sm transition-shadow hover:shadow-md sm:p-9"
            >
              <div className="mb-9 flex items-center justify-between">
                <Badge
                  variant="secondary"
                  className="bg-accent text-accent-foreground"
                >
                  精选阅读
                </Badge>
                <div
                  aria-hidden
                  className="grid size-11 grid-cols-2 gap-1.5 rounded-xl border border-primary/15 bg-accent p-2.5"
                >
                  <span className="rounded-sm bg-primary/80" />
                  <span className="rounded-sm bg-primary/25" />
                  <span className="rounded-sm bg-primary/40" />
                  <span className="rounded-sm bg-primary/60" />
                </div>
              </div>
              <p className="mb-3 text-xs text-muted-foreground">
                {featured.category}
              </p>
              <h2 className="text-2xl font-semibold leading-snug tracking-tight">
                {featured.title}
              </h2>
              <p className="mt-4 line-clamp-2 text-sm leading-7 text-muted-foreground">
                {excerpt(featured)}
              </p>
              <div className="mt-8 flex items-center justify-between border-t pt-5">
                <span className="text-xs text-muted-foreground">
                  {featured.tags.join(" / ")}
                </span>
                <ArrowUpRight className="size-5 text-primary transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5" />
              </div>
            </SafeLink>
          )}
        </section>
        <section id="documents" className="scroll-mt-24 border-t pt-8">
          <div className="mb-7 flex flex-col justify-between gap-5 sm:flex-row sm:items-center">
            <div>
              <h2 className="text-xl font-semibold tracking-tight">持续记录</h2>
              <p className="mt-1.5 text-sm text-muted-foreground">
                产品、工程与协作中的思考
              </p>
            </div>
            <div className="relative w-full sm:w-72">
              <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
              <Input
                aria-label="搜索文档"
                placeholder="搜索文档、分类或标签"
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value);
                  setPage(1);
                }}
                className="h-9 bg-card pl-9"
              />
            </div>
          </div>
          <div className="mb-7 flex flex-wrap gap-2" aria-label="分类筛选">
            {categories.map((c) => (
              <Button
                key={c}
                size="sm"
                variant={category === c ? "default" : "ghost"}
                onClick={() => {
                  setCategory(c);
                  setPage(1);
                }}
                className="h-8 rounded-full px-4 text-xs"
              >
                {c}
              </Button>
            ))}
          </div>
          {["loading", "forbidden", "failure"].includes(state.scenario) ? (
            <ScenarioState
              scenario={state.scenario}
              onReset={() => store.setScenario("normal")}
            />
          ) : state.scenario === "empty" || !filtered.length ? (
            <EmptyState
              title={query ? "没有找到匹配的文档" : "这里等待第一篇文档"}
              description={
                query
                  ? "试试其他关键词，或切换分类。"
                  : "进入创作空间，记录值得分享的想法。"
              }
            />
          ) : (
            <>
              <div className="grid gap-4 md:grid-cols-2">
                {filtered.slice((page - 1) * 8, page * 8).map((a) => (
                  <SafeLink
                    href={`/docs/${a.slug}`}
                    key={a.id}
                    className="group flex min-w-0 flex-col rounded-xl border bg-card p-6 transition-colors hover:border-primary/45"
                  >
                    <p className="mb-3 text-xs text-muted-foreground">
                      {a.category}
                    </p>
                    <h3 className="text-lg font-semibold leading-7 tracking-tight group-hover:text-primary">
                      {a.title}
                    </h3>
                    <p className="mt-3 line-clamp-2 text-sm leading-7 text-muted-foreground">
                      {excerpt(a)}
                    </p>
                    <div className="mt-5 flex items-center justify-between gap-3">
                      <span className="flex flex-wrap gap-2">
                        {a.tags.map((tag) => (
                          <span
                            className="text-xs text-muted-foreground"
                            key={tag}
                          >
                            #{tag}
                          </span>
                        ))}
                      </span>
                      <ArrowRight className="size-4 shrink-0 text-muted-foreground group-hover:text-primary" />
                    </div>
                  </SafeLink>
                ))}
              </div>
              <Pagination
                page={page}
                total={filtered.length}
                onChange={setPage}
              />
            </>
          )}
        </section>
      </main>
      <BlogFooter />
    </div>
  );
}

export function BlogPost({ slug }: { slug: string }) {
  const { state, store } = useDemo();
  const document = Object.values(state.published).find((a) => a.slug === slug);
  const toc = useMemo(() => headings(document?.body ?? ""), [document?.body]);
  return (
    <div className="public-site">
      <BlogHeader />
      <main className="mx-auto max-w-6xl px-5 pb-8 pt-8 sm:px-8 sm:pt-12">
        <SafeLink
          href="/"
          className="mb-9 inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          所有文档
        </SafeLink>
        {["loading", "forbidden", "failure"].includes(state.scenario) ? (
          <ScenarioState
            scenario={state.scenario}
            onReset={() => store.setScenario("normal")}
          />
        ) : !document ? (
          <EmptyState
            title="这篇文档尚未发布"
            description="草稿和已撤回的文档不会向读者公开。"
          />
        ) : (
          <div className="grid gap-12 xl:grid-cols-[minmax(0,720px)_220px] xl:justify-center">
            <article className="mx-auto w-full max-w-[720px]">
              <p className="mb-4 text-sm font-medium text-primary">
                {document.category}
              </p>
              <h1 className="text-[clamp(1.9rem,4vw,2.5rem)] font-semibold leading-[1.35] tracking-tight">
                {document.title}
              </h1>
              <div className="mb-9 mt-6 flex flex-wrap gap-3 border-b pb-7">
                {document.tags.map((tag) => (
                  <span
                    className="inline-flex items-center gap-1.5 text-xs text-muted-foreground"
                    key={tag}
                  >
                    <Tag className="size-3" />
                    {tag}
                  </span>
                ))}
                <span className="ml-auto inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                  <BookOpen className="size-3" />
                  已发布 v{document.revision}
                </span>
              </div>
              <Markdown source={document.body} publicOnly />
              <div className="mt-14 border-t pt-6">
                <SafeLink
                  href="/"
                  className="inline-flex items-center gap-2 text-sm text-primary"
                >
                  继续阅读其他文档
                  <ArrowRight className="size-4" />
                </SafeLink>
              </div>
            </article>
            <aside className="hidden xl:block">
              <nav
                aria-label="文档目录"
                className="sticky top-28 border-l pl-5"
              >
                <p className="mb-5 text-xs font-semibold tracking-wider">
                  本文目录
                </p>
                {toc.map((h, index) => (
                  <a
                    href={`#${h.id}`}
                    key={`${h.id}-${index}`}
                    className={`mb-3 block text-xs leading-5 text-muted-foreground hover:text-primary ${h.level === 3 ? "pl-3" : ""}`}
                  >
                    {h.text}
                  </a>
                ))}
              </nav>
            </aside>
          </div>
        )}
      </main>
      <BlogFooter />
    </div>
  );
}
