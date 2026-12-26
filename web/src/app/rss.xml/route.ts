import { articleCards, origin, publicSite } from "@/lib/api/public";
const xml = (s: string) =>
  s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
export async function GET() {
  const [site, recent] = await Promise.all([publicSite(), articleCards(0, 20)]);
  return new Response(
    '<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>' +
      xml(site.title) +
      "</title><description>" +
      xml(site.description) +
      "</description><link>" +
      origin() +
      "</link>" +
      recent
        .map(
          (a) =>
            "<item><title>" +
            xml(a.title) +
            "</title><link>" +
            origin() +
            "/posts/" +
            a.slug +
            "</link><description>" +
            xml(a.summary || a.body) +
            "</description><pubDate>" +
            new Date(a.published_at!).toUTCString() +
            "</pubDate></item>",
        )
        .join("") +
      "</channel></rss>",
    { headers: { "Content-Type": "application/rss+xml; charset=utf-8" } },
  );
}
