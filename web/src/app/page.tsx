import Link from "next/link";
import Image from "next/image";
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
    <main className="mx-auto max-w-5xl space-y-8 p-6 sm:p-12">
      <header className="flex justify-between gap-4">
        <Link href="/" className="font-semibold">
          {site.logo_asset_id && (
            <Image
              unoptimized
              src={`/api/v1/files/${encodeURIComponent(site.logo_asset_id)}/bytes`}
              alt="站点 Logo"
              width={32}
              height={32}
            />
          )}
          {site.title}
        </Link>
        <Link href="/workspace/documents">进入工作区</Link>
      </header>
      <section>
        <h1 className="text-4xl font-semibold">{site.title}</h1>
        <p className="mt-4 text-muted-foreground">{site.description}</p>
      </section>
      <form className="flex gap-3">
        <label className="flex-1">
          搜索公开知识
          <input
            className="mt-1 w-full rounded border bg-background p-2"
            name="q"
            defaultValue={q}
            maxLength={200}
          />
        </label>
        <button className="self-end rounded border px-4 py-2">搜索</button>
      </form>
      <ul className="divide-y">
        {articles.map((article) => (
          <li key={article.id} className="py-5">
            <Link
              href={`/docs/${encodeURIComponent(article.slug)}`}
              className="text-xl font-medium"
            >
              {article.title}
            </Link>
            <p className="mt-2 text-sm text-muted-foreground">
              {article.category || "未分类"} ·{" "}
              {(article.tags || []).join(" / ")} · v{article.revision}
            </p>
          </li>
        ))}
      </ul>
      {!articles.length && <p>暂无符合条件的公开文档。</p>}
      <nav aria-label="公开文档分页" className="flex gap-5">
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
  );
}
