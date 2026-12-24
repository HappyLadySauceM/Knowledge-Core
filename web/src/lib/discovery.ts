import type { Site, Article, PageSummary } from "./api/types";

export const claudeCrawlers = ["ClaudeBot", "Claude-SearchBot", "Claude-User"];

export function searchTitle(site: Site, title: string) {
  return (site.discovery?.title_template || "{title} · {site}").replace(
    /\{title\}|\{site\}/g,
    (k) => (k === "{site}" ? site.title : title),
  );
}

export function graph(
  site: Site,
  root: string,
  url: string,
  title: string,
  description: string,
  article?: Article | null,
  image?: string,
) {
  const d = site.discovery ?? {};
  const author = { "@id": root + "/#author" };
  const website = { "@id": root + "/#website" };
  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "WebSite",
        ...website,
        url: root + "/",
        name: d.entity || site.title,
        description: site.seo_description || site.description,
        author,
      },
      {
        "@type": "Person",
        ...author,
        name: d.author || site.nickname || site.title,
        description: d.introduction || site.bio || undefined,
        knowsAbout: d.expertise || undefined,
        sameAs: d.same_as?.length ? d.same_as : undefined,
      },
      ...(article
        ? [
            {
              "@type": "BlogPosting",
              url,
              mainEntityOfPage: url,
              headline: article.title,
              description: article.summary || description,
              articleSection: article.category || undefined,
              keywords: article.tags?.join(", ") || undefined,
              datePublished: article.published_at || undefined,
              author,
              isPartOf: website,
              image,
            },
          ]
        : []),
      ...(url === root + "/"
        ? []
        : [
            {
              "@type": "BreadcrumbList",
              itemListElement: [
                {
                  "@type": "ListItem",
                  position: 1,
                  name: site.title,
                  item: root + "/",
                },
                { "@type": "ListItem", position: 2, name: title, item: url },
              ],
            },
          ]),
    ],
  };
}

export function indexEntries(
  site: Site,
  pages: PageSummary[],
  articles: Article[],
) {
  if (site.discovery?.no_index) return [];
  const entries = [
    { path: "/", title: site.title },
    { path: "/categories", title: "分类" },
    { path: "/tags", title: "标签" },
    { path: "/archives", title: "归档" },
  ];
  if (!pages.some((p) => p.slug === "_links"))
    entries.push({ path: "/links", title: "友链" });
  for (const p of pages)
    if (!p.no_index)
      entries.push({
        path:
          p.slug === "_links"
            ? "/links"
            : p.id === site.about_page_id
              ? "/about"
              : "/pages/" + p.slug,
        title: p.title,
      });
  for (const a of articles)
    if (!a.no_index) entries.push({ path: "/posts/" + a.slug, title: a.title });
  return entries;
}
