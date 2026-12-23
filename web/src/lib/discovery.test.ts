import { expect, it } from "vitest";
import type { Site, Article, PageSummary } from "./api/types";
import { indexEntries, searchTitle, graph } from "./discovery";
const site = {
  title: "知识库",
  about_page_id: "about",
  discovery: { title_template: "{title} | {site}" },
} as Site;
it("仅索引允许收录的公开地址，关于页保留一个规范路径", () => {
  const pages = [
    { id: "about", slug: "info" },
    { id: "special", slug: "_links", no_index: true },
    { slug: "other", no_index: true },
  ] as PageSummary[];
  const articles = [
    { slug: "shown" },
    { slug: "excluded", no_index: true },
  ] as Article[];
  expect(indexEntries(site, pages, articles).map((x) => x.path)).toEqual([
    "/",
    "/categories",
    "/tags",
    "/archives",
    "/about",
    "/posts/shown",
  ]);
  expect(
    indexEntries({ ...site, discovery: { no_index: true } }, pages, articles),
  ).toEqual([]);
});
it("标题模板只替换原始占位符，结构化数据不包含文章正文", () => {
  expect(searchTitle(site, "{site}")).toBe("{site} | 知识库");
  const data = graph(
    site,
    "https://example.org",
    "https://example.org/posts/hello",
    "示例",
    "摘要",
    {
      body: "完整正文",
      title: "示例",
      category: "web",
      tags: ["CSS"],
    } as Article,
  );
  expect(JSON.stringify(data)).not.toContain("完整正文");
  expect(data["@graph"].map((n) => n["@type"])).toEqual([
    "WebSite",
    "Person",
    "BlogPosting",
    "BreadcrumbList",
  ]);
});
