"use client";
import { useState, useEffect } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Term } from "@/lib/api/types";
import { Modal } from "./ui/modal";
export function useData<T>(path: string, enabled = true) {
  return useQuery({
    queryKey: [path],
    enabled,
    queryFn: ({ signal }) => api<T>(path, { signal }),
  });
}
export function useTerms() {
  return useData<Term[]>("/blog/terms");
}
export function useStats() {
  return useData<{
    published: number;
    drafts: number;
    pending: number;
    media: number;
    trend: Record<string, number>;
    categories: Record<string, number>;
    tags: Record<string, number>;
  }>("/admin/dashboard");
}
export function useAction() {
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
      await client.invalidateQueries();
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
        <button
          className="rounded-lg bg-foreground text-background px-4 py-2"
          onClick={() => finish(true)}
        >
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
