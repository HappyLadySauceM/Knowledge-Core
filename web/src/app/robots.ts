import { origin, publicSite } from "@/lib/api/public";
import type { MetadataRoute } from "next";
export const dynamic = "force-dynamic";
export default async function robots(): Promise<MetadataRoute.Robots> {
  const { discovery: d } = await publicSite();
  const rules: MetadataRoute.Robots["rules"] = [
    {
      userAgent: "*",
      allow: "/",
      disallow: [
        "/api/v1/admin/",
        "/admin",
        "/account",
        "/login",
        "/force-password-change",
        "/register",
        "/reset-password",
      ],
    },
  ];
  if (d?.block_ai)
    rules.push({
      userAgent: [
        "GPTBot",
        "ClaudeBot",
        "CCBot",
        "Google-Extended",
        "OAI-SearchBot",
      ],
      disallow: "/",
    });
  return {
    rules,
    sitemap: d?.no_index ? undefined : origin() + "/sitemap.xml",
  };
}
