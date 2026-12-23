import { catalog, origin, pages, publicSite } from "@/lib/api/public";
import { indexEntries } from "@/lib/discovery";
export const dynamic = "force-dynamic";
function plain(s: string) {
  return s.replace(/[\r\n]+/g, " ").replace(/[[\]<>\\]/g, "");
}
export async function GET() {
  const site = await publicSite(),
    d = site.discovery;
  if (!d?.llms_enabled || d.block_ai || d.no_index)
    return new Response(null, { status: 404 });
  const [list, articles] = await Promise.all([pages(), catalog()]);
  const links = indexEntries(site, list, articles).map(
    ({ path, title }) => "- [" + plain(title) + "](" + origin() + path + ")",
  );
  return new Response(
    [
      "# " + plain(site.title),
      "",
      "> " + plain(site.seo_description || site.description),
      "",
      "## 公开内容",
      "",
      ...links,
      "",
    ].join("\n"),
    {
      headers: {
        "Content-Type": "text/plain; charset=utf-8",
        "X-Robots-Tag": "noindex",
      },
    },
  );
}
