import { catalog, origin } from "@/lib/api/public";
export const dynamic = "force-dynamic";
export default async function sitemap() {
  return [
    "",
    "/categories",
    "/tags",
    "/archives",
    ...(await catalog()).map((a) => "/posts/" + a.slug),
  ].map((path) => ({ url: origin() + path }));
}
