import { Admin } from "@/components/admin";
import { notFound, redirect } from "next/navigation";
export const viewport = { interactiveWidget: "resizes-content" };
export const metadata = {
  title: "博客管理",
  robots: { index: false, follow: false },
};
export default async function Page({
  params,
}: {
  params: Promise<{ path?: string[] }>;
}) {
  const { path = [] } = await params;
  if (path.length === 1 && path[0] === "account") redirect("/account");
  if (path.length === 1 && path[0] === "mcp") redirect("/admin/ai/mcp");
  if (
    path.length > 2 ||
    (path[1] &&
      path[0] !== "posts" &&
      path[0] !== "pages" &&
      !((path[0] === "calls" || path[0] === "ai") && path[1] === "mcp")) ||
    (path[0] &&
      ![
        "calls",
        "posts",
        "pages",
        "categories",
        "tags",
        "comments",
        "media",
        "links",
        "users",
        "settings",
        "security",
        "ai",
        "updates",
      ].includes(path[0]))
  )
    notFound();
  return <Admin key={path.join("/")} section={path[0] || ""} id={path[1]} />;
}
