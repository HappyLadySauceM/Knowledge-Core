import "server-only";
import { cache } from "react";
import { backendOrigin } from "./upstream";
import type { Article, Site, Friend, PageSummary, PageData } from "./types";

export class PublicAPIError extends Error {
  constructor(public status: number) {
    super("公开内容服务暂时不可用");
  }
}
const read = cache(async <T>(path: string): Promise<T> => {
  const response = await fetch(backendOrigin() + "/api/v1/blog" + path, {
    cache: "no-store",
    signal: AbortSignal.timeout(15000),
  });
  if (!response.ok) throw new PublicAPIError(response.status);
  return ((await response.json()) as { data: T }).data;
});
export const publicSite = () => read<Site>("/site");
export const publicArticle = (slug: string) =>
  read<Article>("/articles/" + encodeURIComponent(slug));
import type { Term } from "./types";
export const terms = () => read<Term[]>("/terms");
export const articleCards = (
  offset: number,
  limit: number,
  category = "",
  tag = "",
) =>
  read<Article[]>(
    "/articles?" +
      new URLSearchParams({
        offset: String(offset),
        limit: String(limit),
        category,
        tag,
        compact: "1",
      }),
  );
export const catalog = cache(async (search = "", directory = false) => {
  const all: Article[] = [];
  for (;;) {
    const rows = await read<Article[]>(
      "/articles?" +
        new URLSearchParams({
          q: search,
          limit: "100",
          offset: String(all.length),
          ...(directory ? { directory: "1" } : { compact: "1" }),
        }),
    );
    all.push(...rows);
    if (rows.length < (directory ? 1000 : 100)) return all;
  }
});
export const origin = () =>
  new URL(process.env.KNOWLEDGE_CORE_WEB_ORIGIN || "https://localhost:3000")
    .origin;

export async function friendLinks() {
  try {
    return await read<Friend[]>("/links");
  } catch (error) {
    if (error instanceof PublicAPIError && error.status === 404) return [];
    throw error;
  }
}
export async function pages() {
  try {
    return await read<PageSummary[]>("/pages");
  } catch (error) {
    if (error instanceof PublicAPIError && error.status === 404) return [];
    throw error;
  }
}
export const publicPage = (slug: string) =>
  read<PageData>("/pages/" + encodeURIComponent(slug));
