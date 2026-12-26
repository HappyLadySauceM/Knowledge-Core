"use client";
import { useState, useEffect } from "react";
import {
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Term } from "@/lib/api/types";
import { Modal } from "./ui/modal";
export function readerListPath(
  q = "",
  status = "",
  sort = "newest",
  offset = 0,
) {
  return (
    "/admin/users?" +
    new URLSearchParams({ q, status, sort, offset: String(offset) })
  );
}
const coverList = "/admin/articles?page=1&compact=1&covers=1&";
export function invalidateMedia(client: QueryClient) {
  return client.invalidateQueries({
    predicate: ({ queryKey }) =>
      queryKey[0] === "files" ||
      queryKey[0] === "/admin/dashboard" ||
      String(queryKey[0]).startsWith(coverList),
  });
}
export function articleListPath(filters: Record<string, string>, page: number) {
  return (
    coverList +
    "limit=10&offset=" +
    page * 10 +
    "&" +
    new URLSearchParams(filters)
  );
}
const taxonomy = ["/blog/terms", "/admin/dashboard"];
const initialQueries: Record<string, string[]> = {
  links: ["/admin/links"],
  pages: ["/admin/pages"],
  users: [readerListPath()],
  tags: taxonomy,
  categories: taxonomy,
  posts: [
    "/blog/terms",
    articleListPath({ q: "", status: "", category: "", tag: "", sort: "" }, 0),
  ],
  comments: ["/admin/comments?page=1&limit=10&status=pending&offset=0"],
  "": [
    "/admin/dashboard",
    "/blog/terms",
    "/admin/articles?page=1&compact=1&limit=5",
    "/admin/comments?page=1&status=pending&limit=4",
  ],
};
const lists = new Set(Object.values(initialQueries).flat());
function deskQuery<T>(path: string) {
  return {
    queryKey: [path],
    staleTime: lists.has(path)
      ? 15_000
      : /^\/admin\/pages\/[^/?]+$/.test(path)
        ? 2000
        : 0,
    queryFn: ({ signal }: { signal: AbortSignal }) => api<T>(path, { signal }),
  };
}
export function loadPageForEdit(client: QueryClient, id: string) {
  const query = deskQuery("/admin/pages/" + id);
  // An editor takes its initial state once. Discard expired drafts before navigation.
  // 编辑器仅在挂载时读取初值，导航前移除过期草稿。
  const state = client.getQueryState(query.queryKey);
  if (
    state?.fetchStatus === "idle" &&
    (state.isInvalidated || Date.now() - state.dataUpdatedAt >= query.staleTime)
  )
    client.removeQueries({
      queryKey: query.queryKey,
      exact: true,
      type: "inactive",
    });
  void client.prefetchQuery(query);
}
export function prefetchSection(client: QueryClient, section: string) {
  for (const path of initialQueries[section] ?? [])
    void client.prefetchQuery(deskQuery(path));
}
export function useData<T>(path: string, enabled = true) {
  return useQuery({ ...deskQuery<T>(path), enabled });
}

export function LoadingRows({ label }: { label: string }) {
  return (
    <span
      role="status"
      className="block space-y-3 py-4 motion-safe:animate-pulse"
    >
      <span className="sr-only">{label}</span>
      {[75, 95, 60].map((width) => (
        <span
          key={width}
          className="block h-8 rounded-lg bg-muted"
          style={{ width: width + "%" }}
        />
      ))}
    </span>
  );
}
export function useTerms() {
  return useData<Term[]>("/blog/terms");
}
export function useStats() {
  return useData<{
    published: number;
    drafts: number;
    pending: number;
    pending_links: number;
    media: number;
    trend: Record<string, number>;
    categories: Record<string, number>;
    tags: Record<string, number>;
  }>("/admin/dashboard");
}
export function useAction(refreshAll = true) {
  const [hint, set] = useState(""),
    [busy, wait] = useState(false),
    client = useQueryClient();
  useEffect(() => {
    if (hint !== "已保存") return;
    const timer = setTimeout(() => set(""), 3200);
    return () => clearTimeout(timer);
  }, [hint]);
  async function run(fn: () => Promise<unknown>) {
    if (busy) return;
    wait(true);
    set("");
    try {
      await fn();
      if (refreshAll) await client.invalidateQueries();
      set("已保存");
    } catch (e) {
      set(message(e));
    } finally {
      wait(false);
    }
  }
  return {
    busy,
    run,
    notice: hint && (
      <p role="status" className="notice">
        {hint}
      </p>
    ),
  };
}
type Question = { text: string; resolve: (result: boolean) => void };
export function ask(text: string) {
  return new Promise<boolean>((resolve) =>
    window.dispatchEvent(
      new CustomEvent("desk-confirm", { detail: { text, resolve } }),
    ),
  );
}

export function ConfirmHost() {
  const [item, set] = useState<Question>();
  useEffect(() => {
    const open = (e: Event) => set((e as CustomEvent<Question>).detail);
    window.addEventListener("desk-confirm", open);
    return () => window.removeEventListener("desk-confirm", open);
  }, []);
  function finish(v: boolean) {
    item?.resolve(v);
    set(undefined);
  }
  return (
    <Modal
      open={!!item}
      title="请确认操作"
      description={item?.text}
      onClose={() => finish(false)}
    >
      <div className="flex justify-end gap-4">
        <button onClick={() => finish(false)}>取消</button>
        <button className="solid" onClick={() => finish(true)}>
          确认
        </button>
      </div>
    </Modal>
  );
}
export function Pager({
  page,
  total,
  go,
}: {
  page: number;
  total: number;
  go: (n: number) => void;
}) {
  return (
    <div className="bar">
      <small className="grow">共 {total} 条记录</small>
      <button disabled={!page} onClick={() => go(page - 1)}>
        上一页
      </button>
      {page + 1} / {Math.max(1, Math.ceil(total / 10))}
      <button disabled={(page + 1) * 10 >= total} onClick={() => go(page + 1)}>
        下一页
      </button>
    </div>
  );
}
