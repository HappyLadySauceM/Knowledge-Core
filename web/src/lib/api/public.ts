import "server-only";
import { cache } from "react";
import { backendOrigin } from "./upstream";
import type { Article, Site } from "./types";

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
export const publicArticles = (search: string, offset: number) =>
  read<Article[]>(
    "/articles?" +
      new URLSearchParams({ q: search, offset: String(offset), limit: "20" }),
  );
