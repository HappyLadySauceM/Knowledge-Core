import Link from "next/link";
import { ArrowRight, BookOpen, Search } from "lucide-react";
import { PublicHeader } from "@/components/public-header";
import { Button } from "@/components/ui/button";
import type { Metadata } from "next";
import { publicArticles, publicSite } from "@/lib/api/public";
export const dynamic = "force-dynamic";
export async function generateMetadata(): Promise<Metadata> {
  const site = await publicSite();
  return {
    title: site.seo_title || site.title,
    description: site.seo_description || site.description,
    ...(process.env.KNOWLEDGE_CORE_WEB_ORIGIN
      ? { metadataBase: new URL(process.env.KNOWLEDGE_CORE_WEB_ORIGIN) }
      : {}),
    openGraph: {
      title: site.seo_title || site.title,
      description: site.seo_description || site.description,
      ...(site.share_image_asset_id
        ? {
            images: [
              `/api/v1/files/${encodeURIComponent(site.share_image_asset_id)}/bytes`,
            ],
          }
        : {}),
    },
    robots: { index: true, follow: true },
  };
}
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ q?: string; offset?: string }>;
}) {
  const params = await searchParams,
    q = (params.q || "").slice(0, 200),
    value = Number(params.offset || 0),
    offset = Number.isSafeInteger(value) && value >= 0 ? value : 0;
  const [site, articles] = await Promise.all([
    publicSite(),
    publicArticles(q, offset),
  ]);
  return (
    <div className="real-public-site min-h-dvh">
      <PublicHeader title={site.title} logo={site.logo_asset_id} />
      <main className="mx-auto max-w-6xl px-5 pb-16 pt-12 sm:px-8 sm:pt-20">
        <section className="max-w-3xl">
          <p className="mb-5 flex items-center gap-2 text-sm font-medium text-primary">
            <BookOpen className="size-4" aria-hidden="true" />
            公开知识库
          </p>
          <h1 className="break-words text-4xl font-semibold leading-tight tracking-tight sm:text-5xl">
            {site.title}
          </h1>
          {site.description && (
            <p className="mt-6 max-w-2xl text-lg leading-8 text-muted-foreground">
              {site.description}
            </p>
          )}
        </section>
        <form
          className="mt-10 flex items-end gap-3 rounded-xl border bg-card p-4 sm:p-5"
          role="search"
        >
          <label className="min-w-0 flex-1 text-sm font-medium">
            搜索公开知识
            <input
              className="mt-2 min-h-11 w-full rounded-lg border bg-background px-3 py-2 font-normal"
              name="q"
              defaultValue={q}
              maxLength={200}
              placeholder="输入标题或正文关键词"
            />
          </label>
          <Button className="min-h-11">
            <Search className="size-4" aria-hidden="true" />
            搜索
          </Button>
        </form>
        <div className="mb-5 mt-12 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-xl font-semibold">
            {q ? "搜索结果" : "已发布文档"}
          </h2>
          {q && (
            <Link
              href="/"
              className="text-sm text-primary underline underline-offset-4"
            >
              清除搜索
            </Link>
          )}
        </div>
        <ul className="grid gap-5 md:grid-cols-2">
          {articles.map((article) => (
            <li
              key={article.id}
              className="min-w-0 rounded-xl border bg-card p-6 transition-colors hover:border-primary/40 sm:p-8"
            >
              <Link
                href={`/docs/${encodeURIComponent(article.slug)}`}
                className="group flex items-start justify-between gap-4 break-words text-xl font-medium leading-relaxed hover:text-primary"
              >
                <span className="min-w-0">{article.title}</span>
                <ArrowRight
                  className="mt-1.5 size-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-1"
                  aria-hidden="true"
                />
              </Link>
              <p className="mt-2 text-sm text-muted-foreground">
                {article.category || "未分类"} ·{" "}
                {(article.tags || []).join(" / ")} · v{article.revision}
              </p>
            </li>
          ))}
        </ul>
        {!articles.length && (
          <div className="rounded-xl border border-dashed bg-card px-6 py-14 text-center">
            <p className="font-medium">暂无符合条件的公开文档。</p>
            <p className="mt-3 text-sm text-muted-foreground">
              {q
                ? "尝试其他关键词，或清除搜索条件。"
                : "公开发布的内容将在这里展示。"}
            </p>
          </div>
        )}
        <nav
          aria-label="公开文档分页"
          className="mt-8 flex items-center gap-5 text-sm text-primary"
        >
          {offset > 0 && (
            <Link
              href={`/?${new URLSearchParams({ q, offset: String(Math.max(0, offset - 20)) })}`}
            >
              上一页
            </Link>
          )}
          {articles.length === 20 && (
            <Link
              href={`/?${new URLSearchParams({ q, offset: String(offset + 20) })}`}
            >
              下一页
            </Link>
          )}
        </nav>
      </main>
      <footer className="border-t px-5 py-8 text-center text-sm text-muted-foreground">
        公开页仅展示已发布版本，草稿与审核内容不会在此出现。
      </footer>
    </div>
  );
}
