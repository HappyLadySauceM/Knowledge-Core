import type { Metadata } from "next";
import { createFixtures } from "@/lib/demo/fixtures";
import { BlogPost } from "@/components/blog";

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const { slug } = await params;
  const post = Object.values(createFixtures().published).find(
    (a) => a.slug === slug,
  );
  return {
    title: post?.title ?? "文章阅读",
    robots: { index: false, follow: false },
  };
}
export default async function Page({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  return <BlogPost slug={slug} />;
}
