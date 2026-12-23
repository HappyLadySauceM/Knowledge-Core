"use client";
import { useState } from "react";
import { Modal } from "./ui/modal";
import { api, message } from "@/lib/api/client";
import {
  readBundle,
  uploadNoteAsset,
  internal,
  type Note,
} from "@/lib/notebook";
import { replaceRefs, resourceLink } from "@/lib/headings";
import type { Article, Term } from "@/lib/api/types";
export async function createTerm(kind: Term["kind"], name: string) {
  const slug = "n-" + crypto.randomUUID().slice(0, 12);
  await api("/admin/terms/" + kind + "/" + slug, {
    method: "POST",
    body: { name },
  });
  return slug;
}
function siteAsset(url: string) {
  const prefix = location.origin + "/api/v1/files/";
  if (!url.startsWith(prefix)) return "";
  return /^([\w-]+)\/bytes$/.exec(url.slice(prefix.length))?.[1] || "";
}
export function NoteImport({
  posts,
  terms,
  close,
  apply,
}: {
  posts: Article[];
  terms: Term[];
  close: () => void;
  apply: (n: Note) => Promise<void>;
}) {
  const [data, set] = useState<Awaited<ReturnType<typeof readBundle>>>(),
    [error, fail] = useState(""),
    [busy, wait] = useState(false),
    [mapping, map] = useState<Record<string, string>>({}),
    [omit, skip] = useState<string[]>([]);
  const paths = [...new Set(data?.local.values())];
  const fields: [Term["kind"], string][] = data
    ? [
        ...(data.note.category
          ? [
              ["categories" as const, data.note.category] as [
                "categories",
                string,
              ],
            ]
          : []),
        ...data.labels.map((t) => ["tags", t] as ["tags", string]),
      ]
    : [];
  const resolve = (kind: string, name: string) =>
    mapping[kind + name] ??
    terms.find((t) => t.kind === kind && (t.name === name || t.slug === name))
      ?.slug ??
    "+";
  async function run(fn: () => Promise<void>) {
    wait(true);
    fail("");
    try {
      await fn();
    } catch (e) {
      fail(message(e));
    } finally {
      wait(false);
    }
  }
  async function confirm() {
    if (!data) return;
    const ids = new Map<string, string>(),
      assigned = new Map<string, string>();
    for (const [kind, name] of fields) {
      const v = resolve(kind, name);
      assigned.set(kind + name, v === "+" ? await createTerm(kind, name) : v);
    }
    for (const path of paths) {
      if (omit.includes(path)) continue;
      const a = await uploadNoteAsset(
        new File(
          [new Uint8Array(data.files.get(path)!)],
          path.split("/").pop()!,
        ),
      );
      ids.set(path, a.id);
    }
    const body = replaceRefs(data.note.body, data.refs, (r) => {
      const id = ids.get(data.local.get(r.url) || "");
      if (siteAsset(r.url)) return resourceLink(r, "asset:" + siteAsset(r.url));
      if (id)
        return resourceLink(
          { ...r, image: r.image && /\.(png|gif|webp|jpe?g)$/i.test(r.url) },
          "asset:" + id,
        );
      const dest = internal(r, posts);
      if (dest && !r.wiki) return resourceLink(r, dest);
    });
    const slug =
      /^[a-z0-9][a-z0-9-]{0,99}$/.test(data.note.slug) &&
      !posts.some((p) => p.slug === data.note.slug)
        ? data.note.slug
        : "post-" + crypto.randomUUID();
    await apply({
      ...data.note,
      slug,
      body,
      cover:
        ids.get(data.local.get(data.note.cover) || "") ||
        siteAsset(data.note.cover),
      category: assigned.get("categories" + data.note.category) || "",
      tags: [
        ...new Set(
          data.labels
            .map((t) => assigned.get("tags" + t) || "")
            .filter(Boolean),
        ),
      ],
    });
  }
  return (
    <Modal
      title="导入 Obsidian 笔记"
      open
      onClose={() => {
        if (!busy) close();
      }}
      description="选择单篇 .md 或含一篇笔记和附件的 ZIP。导入到新草稿，附件默认私有。"
    >
      <input
        type="file"
        accept=".md,.zip"
        disabled={busy}
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f)
            run(async () => {
              set(undefined);
              map({});
              skip([]);
              set(await readBundle(f));
            });
        }}
      />
      {data && (
        <>
          <h3 className="font-bold">
            {data.note.title} · {data.note.body.length} 字
          </h3>
          <p className="max-h-32 overflow-auto text-sm whitespace-pre-wrap">
            {data.note.body.slice(0, 500)}
          </p>
          {posts.some(
            (a) => a.title === data.note.title || a.slug === data.note.slug,
          ) && <p>发现同名文章或相同链接，将单独创建草稿。</p>}
          {fields.map(([kind, name]) => (
            <label key={kind + name} className="row">
              {kind === "tags" ? "标签" : "分类"} · {name}
              <select
                value={resolve(kind, name)}
                onChange={(e) =>
                  map({ ...mapping, [kind + name]: e.target.value })
                }
              >
                <option value="+">新建</option>
                <option value="">忽略</option>
                {terms
                  .filter((t) => t.kind === kind)
                  .map((t) => (
                    <option key={t.slug} value={t.slug}>
                      {t.name}
                    </option>
                  ))}
              </select>
            </label>
          ))}
          {paths.map((path) => (
            <label key={path}>
              <input
                type="checkbox"
                checked={!omit.includes(path)}
                onChange={(e) =>
                  skip(
                    e.target.checked
                      ? omit.filter((p) => p !== path)
                      : [...omit, path],
                  )
                }
              />{" "}
              {path}
            </label>
          ))}
          {data.note.cover &&
            !siteAsset(data.note.cover) &&
            !data.local.has(data.note.cover) && (
              <p>未找到本地封面，请在导入后重新选择。</p>
            )}
          {data.refs
            .filter(
              (r) =>
                !data.local.has(r.url) &&
                !internal(r, posts) &&
                !/^(https?:|#|\/posts\/)/.test(r.url),
            )
            .map((r) => (
              <p key={r.from}>未解析，将保留原文 · {r.url}</p>
            ))}
          <button
            className="solid"
            disabled={busy}
            onClick={() => run(confirm)}
          >
            导入为新草稿
          </button>
        </>
      )}
      {busy && <p>处理中…</p>}
      {error && <p role="alert">{error}</p>}
    </Modal>
  );
}

import { useQueryClient } from "@tanstack/react-query";
import { readVault, importVault, exportVault, allArticles } from "@/lib/vault";
export function VaultButton() {
  const [open, set] = useState(false);
  return (
    <>
      <button onClick={() => set(true)}>Obsidian 笔记库</button>
      {open && <VaultDialog close={() => set(false)} />}
    </>
  );
}
export function VaultDialog({ close }: { close: () => void }) {
  const [plan, set] = useState<Awaited<ReturnType<typeof readVault>>>(),
    [status, progress] = useState(""),
    [error, fail] = useState(""),
    [busy, wait] = useState(false);
  const client = useQueryClient();
  async function run(fn: () => Promise<void>) {
    wait(true);
    fail("");
    progress("正在读取…");
    try {
      await fn();
    } catch (e) {
      fail(message(e));
      set(undefined);
    } finally {
      wait(false);
    }
  }
  return (
    <Modal
      open
      title="Obsidian 笔记库"
      description="上传笔记库 ZIP，保留目录、关联笔记与附件。每篇新建为草稿，附件默认私有。不会覆盖同名文章。"
      onClose={() => {
        if (!busy) close();
      }}
    >
      <p className="text-xs text-muted-foreground">
        最多 4096 个条目，合计 100 MiB，单个附件 20
        MiB。跳过隐藏目录、插件配置和不支持的格式。
      </p>
      <input
        type="file"
        accept=".zip"
        aria-label="选择笔记库 ZIP"
        disabled={busy}
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f)
            void run(async () => {
              set(undefined);
              set(await readVault(f, await allArticles()));
              progress("");
            });
        }}
      />
      {plan && (
        <>
          <b>
            {plan.notes.size} 篇笔记 · {plan.files.size - plan.notes.size}{" "}
            个附件
          </b>
          <div className="max-h-48 overflow-auto text-sm break-all">
            {Array.from(plan.notes.keys(), (p) => (
              <p key={p}>{p}</p>
            ))}
            {plan.missing.length > 0 && (
              <details>
                <summary>
                  未解析的引用将保留原文 · {plan.missing.length}
                </summary>
                {plan.missing.map((m) => (
                  <p key={m}>{m}</p>
                ))}
              </details>
            )}
          </div>
          <button
            className="solid"
            disabled={busy}
            onClick={() =>
              run(async () => {
                try {
                  const count = await importVault(
                    plan,
                    await api<Term[]>("/blog/terms"),
                    createTerm,
                    progress,
                  );
                  set(undefined);
                  progress("已导入 " + count + " 篇草稿");
                } finally {
                  await client.invalidateQueries();
                }
              })
            }
          >
            批量导入草稿
          </button>
        </>
      )}
      {status && <p role="status">{status}</p>}
      {error && <p role="alert">{error}。已完成的操作会保留，请检查后再试。</p>}
      <div className="border-t pt-4 grid gap-2">
        <small>
          导出包含全站文章的最新草稿、私有属性和关联附件，请妥善保管。
        </small>
        <button
          className="solid"
          disabled={busy}
          onClick={() =>
            run(async () => {
              const posts = await allArticles();
              if (!posts.length) throw Error("暂无文章");
              await exportVault(
                posts,
                await api<Term[]>("/blog/terms"),
                progress,
              );
              progress("已打包 " + posts.length + " 篇笔记");
            })
          }
        >
          导出整个笔记库
        </button>
      </div>
    </Modal>
  );
}
