import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { PublicHeader } from "@/components/public-header";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { PublicAPIError, publicArticle, publicSite } from "@/lib/api/public";
import { Markdown } from "@/components/markdown";
export const dynamic = "force-dynamic";
async function article(slug: string) {
  try {
    return await publicArticle(slug);
  } catch (error) {
    if (error instanceof PublicAPIError && error.status === 404) notFound();
    throw error;
  }
}
export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const [value, site] = await Promise.all([
    article((await params).slug),
    publicSite(),
  ]);
  return {
    title: value.title,
    description: value.body.replace(/[#*`>]/g, "").slice(0, 180),
    robots: { index: true, follow: true },
    ...(process.env.KNOWLEDGE_CORE_WEB_ORIGIN
      ? { metadataBase: new URL(process.env.KNOWLEDGE_CORE_WEB_ORIGIN) }
      : {}),
    openGraph: {
      title: value.title,
      ...(site.share_image_asset_id
        ? {
            images: [
              `/api/v1/files/${encodeURIComponent(site.share_image_asset_id)}/bytes`,
            ],
          }
        : {}),
    },
    ...(process.env.KNOWLEDGE_CORE_WEB_ORIGIN
      ? {
          alternates: {
            canonical: new URL(
              `/docs/${encodeURIComponent(value.slug)}`,
              process.env.KNOWLEDGE_CORE_WEB_ORIGIN,
            ).toString(),
          },
        }
      : {}),
  };
}
export default async function Page({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const [value, site] = await Promise.all([
    article((await params).slug),
    publicSite(),
  ]);
  return (
    <div className="real-public-site min-h-dvh">
      <PublicHeader title={site.title} logo={site.logo_asset_id} reading />
      <main className="mx-auto max-w-[860px] px-5 py-10 sm:px-10 sm:py-16">
        <Link
          href="/"
          className="mb-10 inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeft className="size-4" aria-hidden="true" />
          返回公开知识库
        </Link>
        <article>
          <header className="mb-10 border-y bg-card py-8 sm:mb-12">
            <p className="mb-4 text-sm font-medium text-primary">
              {value.category || "未分类"}
            </p>
            <h1 className="break-words text-3xl font-semibold leading-tight tracking-tight sm:text-4xl">
              {value.title}
            </h1>
            <div className="mt-6 flex flex-wrap gap-3 text-sm text-muted-foreground">
              <span>发布版本 v{value.revision}</span>
              {(value.tags || []).map((tag) => (
                <span
                  key={tag}
                  className="rounded-md border bg-muted/40 px-3 py-0.5"
                >
                  {tag}
                </span>
              ))}
            </div>
          </header>
          <Markdown source={value.body} publicOnly />
        </article>
        <footer className="mt-14 border-t pt-8">
          <Link
            href="/"
            className="inline-flex min-h-11 items-center gap-2 text-sm text-primary"
          >
            <ArrowLeft className="size-4" aria-hidden="true" />
            继续浏览知识库
          </Link>
        </footer>
      </main>
    </div>
  );
}
