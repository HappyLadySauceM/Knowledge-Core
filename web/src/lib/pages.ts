import type { Site, SiteLink, PageSummary } from "./api/types";

export const linksPageID = "00000000-0000-4000-8000-000000000002";
export const layoutTabs = {
  navigation: "顶部导航",
  footer: "页脚管理",
  social: "社交媒体",
} as const;
export type LayoutTab = keyof typeof layoutTabs;

export function navigationGroups(links: SiteLink[]) {
  const groups: SiteLink[][] = [];
  const named = new Map<string, SiteLink[]>();
  for (const l of links) {
    const name = l.group;
    const group = name && named.get(name);
    if (group) group.push(l);
    else {
      const row = [l];
      groups.push(row);
      if (name) named.set(name, row);
    }
  }
  return groups;
}

export function sitePayload({ version, ...values }: Site) {
  const discovery = values.discovery;
  return {
    ...values,
    discovery: discovery
      ? {
          ...discovery,
          same_as:
            discovery.same_as?.map((s) => s.trim()).filter(Boolean) ?? [],
        }
      : undefined,
    expected_version: version,
  };
}

export const builtins = [
  ["首页", "/"],
  ["分类", "/categories"],
  ["标签", "/tags"],
  ["归档", "/archives"],
  ["关于", "/about"],
  ["友链", "/links"],
  ["搜索", "/search"],
  ["订阅", "/rss.xml"],
  ["站点地图", "/sitemap.xml"],
] as const;
export const defaultBottom: SiteLink[] = [
  { label: "关于", url: "/about", group: "" },
];
export const defaultNav: SiteLink[] = builtins
  .slice(0, 5)
  .map(([label, url]) => ({ label, url, group: "" }));

export function publishedSite(site: Site, pages: PageSummary[]): Site {
  const index = new Map(pages.map((v) => [v.id, v.slug]));
  const about = index.has(site.about_page_id) ? site.about_page_id : "";
  const resolve = (links: SiteLink[]) =>
    links.flatMap((l) => {
      if (l.hidden) return [];
      const slug = l.page_id && index.get(l.page_id);
      if ((l.page_id && !slug) || (!about && l.url === "/about")) return [];
      return [{ ...l, url: slug ? "/pages/" + slug : l.url }];
    });
  return {
    ...site,
    about_page_id: about,
    navigation: resolve(site.navigation ?? defaultNav),
    bottom_links: resolve(site.bottom_links ?? defaultBottom),
    footer_links: resolve(site.footer_links ?? []),
  };
}
