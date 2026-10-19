import Link from "next/link";
import Image from "next/image";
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
    <main className="mx-auto max-w-4xl space-y-7 p-6 sm:p-12">
      <header className="flex justify-between">
        <Link href="/">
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
        <Link href="/workspace/documents">工作区</Link>
      </header>
      <article>
        <h1 className="mb-4 text-4xl font-semibold">{value.title}</h1>
        <p className="mb-8 text-sm text-muted-foreground">
          {value.category} · {(value.tags || []).join(" / ")} · 发布版本 v
          {value.revision}
        </p>
        <Markdown source={value.body} publicOnly />
      </article>
    </main>
  );
}
