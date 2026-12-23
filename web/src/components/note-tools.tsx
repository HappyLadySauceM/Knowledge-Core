"use client";
import { useState, useEffect, useMemo } from "react";
import { diffLines } from "diff";
import {
  ChevronRight,
  ChevronDown,
  Search,
  Link2,
  FileImage,
} from "lucide-react";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import { inspectNote, resourceLink, type Reference } from "@/lib/headings";
import { draft, internal, userProperties, type Note } from "@/lib/notebook";
import type { Article, Asset } from "@/lib/api/types";
import { useData, ask } from "./desk-data";
import { Markdown } from "./markdown";
import { ReferenceCard } from "./reference-card";
import { StateBadge } from "./overview";
import { SafeLink } from "./providers";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import { AssetPicker } from "./real/files";
import { fileBytes } from "./real/file-preview";
import Image from "next/image";
import { defaultUrlTransform } from "react-markdown";
function Resource({
  r,
  posts,
  jump,
  replace,
}: {
  r: Reference;
  posts: Article[];
  jump: (offset: number) => void;
  replace: (r: Reference, v: string) => void;
}) {
  const [editing, edit] = useState(false),
    [picking, choose] = useState(false),
    [label, rename] = useState(r.label),
    [url, set] = useState(r.url),
    [info, hint] = useState("");
  const asset = r.url.startsWith("asset:"),
    file = useData<Asset>(
      "/admin/files/" + encodeURIComponent(r.url.slice(6)),
      asset,
    );
  const dest = internal(r, posts) || r.url;
  const target = posts.find((p) => "/posts/" + p.slug === dest.split("#")[0]);
  const missing =
    file.error ||
    (!asset &&
      !/^(https?:|mailto:|#)/.test(dest) &&
      !posts.some((p) => "/posts/" + p.slug === dest.split("#")[0]));
  return (
    <div className="resource">
      <button onClick={() => edit(true)}>
        {asset ? <FileImage size={15} /> : <Link2 size={15} />}
        {file.data?.name || r.label || r.url}
      </button>
      <small>
        {missing ? "未解析 · " : ""}
        {asset
          ? file.data?.visibility === "private"
            ? "私有附件"
            : "媒体附件"
          : dest}
      </small>
      <Sheet open={editing} onOpenChange={edit}>
        <SheetContent className="writer-sheet resource-sheet">
          <SheetTitle>{asset ? "媒体附件" : "编辑链接"}</SheetTitle>
          <SheetDescription>
            {file.data?.name || r.label || r.url}
          </SheetDescription>
          <div className="sheet-scroll">
            {file.data?.kind === "image" && (
              <Image
                unoptimized
                width={620}
                height={360}
                src={fileBytes(file.data.id)}
                alt={file.data.name}
                className="rounded-xl object-contain max-h-[36vh]"
              />
            )}
            <div className="sheet-actions">
              <button
                onClick={() => {
                  edit(false);
                  jump(r.from);
                }}
              >
                定位原文
              </button>
              <button
                disabled={asset && !file.data}
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(
                      asset && file.data
                        ? resourceLink(
                            {
                              ...r,
                              label: r.label || file.data.name,
                              image: file.data.kind === "image",
                            },
                            r.url,
                          )
                        : dest,
                    );
                    hint("已复制");
                  } catch {
                    hint("复制失败");
                  }
                }}
              >
                {info || "复制"}
              </button>
              {target && (
                <SafeLink href={"/admin/posts/" + target.id}>打开笔记</SafeLink>
              )}
              {asset && file.data && (
                <a href={fileBytes(file.data.id)} download={file.data.name}>
                  下载附件
                </a>
              )}
              {!target && /^https?:/.test(dest) && (
                <a href={dest} target="_blank" rel="noreferrer">
                  打开链接
                </a>
              )}
            </div>
            {editing && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  const value = url.trim();
                  if (
                    !value ||
                    (!/^asset:[\w-]+$/.test(value) &&
                      !defaultUrlTransform(value))
                  ) {
                    hint("请输入有效链接");
                    return;
                  }
                  replace(r, resourceLink({ ...r, label }, value));
                  edit(false);
                }}
              >
                <label>
                  显示文字
                  <input
                    value={label}
                    onChange={(e) => rename(e.target.value)}
                  />
                </label>
                <label>
                  目标链接
                  <input
                    aria-label="目标链接"
                    required
                    value={url}
                    onChange={(e) => set(e.target.value)}
                  />
                </label>
                <div className="sheet-actions">
                  <button type="button" onClick={() => choose(true)}>
                    从媒体库替换
                  </button>
                  <button className="primary-action">应用修改</button>
                </div>
              </form>
            )}
          </div>
          {picking && (
            <AssetPicker
              onClose={() => choose(false)}
              onPick={(a) => {
                set("asset:" + a.id);
                rename(a.name);
                choose(false);
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
export function NoteTools({
  tab,
  revision,
  publishedRevision,
  note,
  id,
  posts,
  line,
  jump,
  replace,
  restore,
  download,
}: {
  tab: string;
  revision?: number;
  publishedRevision?: number;
  note: Note;
  id?: string;
  posts: Article[];
  line: number;
  jump: (offset: number) => void;
  replace: (r: Reference, v: string) => void;
  restore: (n: Note) => void;
  download: (n: Note, bundle: boolean) => void;
}) {
  const [q, search] = useState(""),
    [folded, fold] = useState<number[]>([]),
    [version, pick] = useState<Article>(),
    [diff, compare] = useState(true),
    [baseline, against] = useState("previous"),
    [current, track] = useState(0);
  const { outline, refs } = useMemo(() => inspectNote(note.body), [note.body]);
  useEffect(() => {
    const host = document.querySelector(".paper-scroll");
    const update = () => {
      const y = (host?.getBoundingClientRect().top || 0) + 80;
      const hs = [
        ...document.querySelectorAll<HTMLElement>(
          ".paper-scroll :is(.reading,.bn-editor) :is(h1,h2,h3,h4,h5,h6)",
        ),
      ];
      const h = hs.filter((el) => el.getBoundingClientRect().top <= y).at(-1);
      if (!h) track(0);
      else
        track(
          outline.find(
            (o) =>
              o.id === h.id ||
              o.text === h.textContent?.replace(/^#+\s*/, "").trim(),
          )?.line || 0,
        );
    };
    host?.addEventListener("scroll", update);
    return () => host?.removeEventListener("scroll", update);
  }, [outline]);
  const versions = useInfiniteQuery({
    queryKey: ["history", id],
    enabled: tab === "历史版本" && !!id,
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      api<Article[]>(
        "/admin/articles/" + id + "/revisions?limit=25&offset=" + pageParam,
      ),
    getNextPageParam: (last, pages) =>
      last.length === 25 ? pages.length * 25 : undefined,
  });
  const [checked, select] = useState<number[]>([]);
  const deletion = useMutation({
    mutationFn: (numbers: number[]) =>
      api(
        "/admin/articles/" +
          id +
          "/revisions" +
          (numbers.length === 1 ? "/" + numbers[0] : ""),
        {
          method: "DELETE",
          body: numbers.length === 1 ? undefined : { revisions: numbers },
        },
      ),
    onSuccess: (_, numbers) => {
      pick((item) =>
        item && numbers.includes(item.revision) ? undefined : item,
      );
      select((items) => items.filter((n) => !numbers.includes(n)));
    },
    onSettled: () => versions.refetch(),
  });
  const focus = outline.filter((h) => h.line <= (current || line)).at(-1);
  const history = versions.data?.pages.flat() || [];
  const canDelete = (n: number) => n !== revision && n !== publishedRevision;
  const eligible = history.map((v) => v.revision).filter(canDelete);
  const selected = eligible.filter((n) => checked.includes(n));
  const previous = history.find(
    (v) => version && v.revision < version.revision,
  );
  const other = history.find((v) => String(v.revision) === baseline);
  const before = baseline === "current" ? version : other || previous;
  if (tab === "历史版本")
    return (
      <>
        {!id && "保存后即可查看历史版本"}
        {versions.error && message(versions.error)}
        {!!eligible.length && (
          <div className="history-actions">
            <label>
              <input
                type="checkbox"
                checked={selected.length === Math.min(eligible.length, 500)}
                disabled={deletion.isPending}
                onChange={(e) =>
                  select(e.target.checked ? eligible.slice(0, 500) : [])
                }
              />
              {eligible.length > 500 ? "选择前 500 条" : "全选已加载"}
            </label>
            <button
              disabled={!selected.length || deletion.isPending}
              onClick={async () => {
                if (
                  await ask(
                    "确定删除选中的 " +
                      selected.length +
                      " 条历史版本？删除后无法恢复。",
                  )
                )
                  deletion.mutate(selected);
              }}
            >
              批量删除{selected.length ? " (" + selected.length + ")" : ""}
            </button>
          </div>
        )}
        {!version && deletion.error && (
          <p role="alert">{message(deletion.error)}</p>
        )}
        {history.map((v) => (
          <div className="history-row" key={v.revision}>
            <input
              type="checkbox"
              aria-label={"选择修订 " + v.revision}
              checked={selected.includes(v.revision)}
              disabled={
                !canDelete(v.revision) ||
                deletion.isPending ||
                (selected.length >= 500 && !selected.includes(v.revision))
              }
              onChange={(e) =>
                select(
                  e.target.checked
                    ? [...selected, v.revision]
                    : selected.filter((n) => n !== v.revision),
                )
              }
            />

            <button
              className="version"
              disabled={deletion.isPending}
              onClick={() => {
                deletion.reset();
                pick(v);
                if (history.at(-1) === v && versions.hasNextPage)
                  void versions.fetchNextPage();
                compare(true);
                against("previous");
              }}
            >
              <b>{v.autosave ? "自动保存" : "修订 " + v.revision}</b>
              {v.revision === revision ? " · 当前" : ""}
              {v.revision === publishedRevision ? " · 已发布" : ""} ·{" "}
              {v.body.length} 字<small>{v.title}</small>
            </button>
          </div>
        ))}
        {versions.hasNextPage && (
          <button onClick={() => versions.fetchNextPage()}>更早版本</button>
        )}
        <Sheet
          open={!!version}
          onOpenChange={(open) => {
            if (!open) pick(undefined);
          }}
        >
          <SheetContent className="writer-sheet version-sheet">
            <SheetTitle>
              {version?.autosave ? "自动保存" : "修订 " + version?.revision}
            </SheetTitle>
            <SheetDescription>
              恢复到草稿后，已发布内容保持不变。
            </SheetDescription>
            {version && (
              <>
                <div className="sheet-actions">
                  <button aria-pressed={diff} onClick={() => compare(true)}>
                    版本变更
                  </button>
                  <button aria-pressed={!diff} onClick={() => compare(false)}>
                    完整查看
                  </button>
                  {diff && (
                    <>
                      {versions.hasNextPage && (
                        <button
                          disabled={versions.isFetchingNextPage}
                          onClick={() => versions.fetchNextPage()}
                        >
                          载入更早版本
                        </button>
                      )}
                      <select
                        aria-label="比较版本"
                        value={baseline}
                        onChange={(e) => against(e.target.value)}
                      >
                        <option value="previous">
                          {previous
                            ? "上一版 → 当前所选"
                            : "初始内容 → 当前所选"}
                        </option>
                        <option value="current">当前所选 → 编辑中</option>
                        {history
                          .filter((v) => v.revision !== version.revision)
                          .map((v) => (
                            <option key={v.revision} value={v.revision}>
                              修订 {v.revision} → 当前所选
                            </option>
                          ))}
                      </select>
                    </>
                  )}
                </div>
                <div key={String(diff) + baseline} className="sheet-scroll">
                  {diff ? (
                    <Changes
                      before={before && draft(before)}
                      after={baseline === "current" ? note : draft(version)}
                    />
                  ) : (
                    <>
                      {version.cover && (
                        <Image
                          unoptimized
                          alt="文章封面"
                          width={900}
                          height={270}
                          src={fileBytes(version.cover)}
                          className="rounded-xl max-h-64 object-contain"
                        />
                      )}
                      <h2 className="text-2xl font-bold my-5">
                        {version.title}
                      </h2>
                      <p className="text-muted-foreground">
                        {[version.category, ...(version.tags || [])]
                          .filter(Boolean)
                          .join(" · ")}
                      </p>
                      <p className="my-3">{version.summary}</p>
                      <Markdown source={version.body} posts={posts} />
                    </>
                  )}
                </div>
                <div className="sheet-actions">
                  {deletion.error && (
                    <span role="alert" className="text-destructive">
                      {message(deletion.error)}
                    </span>
                  )}
                  {canDelete(version.revision) && (
                    <button
                      className="text-destructive"
                      disabled={deletion.isPending}
                      onClick={async () => {
                        if (
                          await ask(
                            "确定删除修订 " +
                              version.revision +
                              "？删除后无法恢复。",
                          )
                        )
                          deletion.mutate([version.revision]);
                      }}
                    >
                      删除版本
                    </button>
                  )}
                  <button onClick={() => download(draft(version), false)}>
                    导出 MD
                  </button>
                  <button onClick={() => download(draft(version), true)}>
                    导出 ZIP
                  </button>
                  <button
                    className="primary-action"
                    onClick={async () => {
                      if (await ask("将该版本恢复为新草稿？")) {
                        restore(draft(version));
                        pick(undefined);
                      }
                    }}
                  >
                    恢复为草稿
                  </button>
                </div>
              </>
            )}
          </SheetContent>
        </Sheet>
      </>
    );
  const backlinks =
    tab === "资源链接" && note.slug
      ? posts.filter(
          (p) =>
            p.id !== id &&
            inspectNote(p.body).refs.some(
              (r) =>
                (internal(r, posts) || r.url).split("#")[0] ===
                "/posts/" + note.slug,
            ),
        )
      : [];
  if (tab === "资源链接")
    return (
      <>
        <section className="references note-references">
          <h3>
            <span>链接到当前笔记</span>
            <small>{backlinks.length} 篇</small>
          </h3>
          {backlinks.length ? (
            <ul>
              {backlinks.map((p) => (
                <li key={p.id}>
                  <ReferenceCard articleId={p.id} title={p.title}>
                    <StateBadge a={p} />
                  </ReferenceCard>
                </li>
              ))}
            </ul>
          ) : (
            <p>暂无反向链接</p>
          )}
        </section>
        <h3 className="ref-label">正文链接与附件 · {refs.length}</h3>
        {!refs.length && "正文中尚无链接"}
        {refs.map((r) => (
          <Resource
            r={r}
            key={r.from + r.url}
            posts={posts}
            jump={jump}
            replace={replace}
          />
        ))}
      </>
    );
  return (
    <>
      <label className="tool-search">
        <Search size={15} />
        <input
          placeholder="查找标题"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
      </label>
      {!outline.length && <small>添加标题后将生成大纲</small>}
      {outline.map((h, i) => {
        if (
          !h.text.toLowerCase().includes(q.toLowerCase()) ||
          (!q &&
            folded.some(
              (j) =>
                j < i &&
                outline[j] &&
                outline
                  .slice(j + 1, i + 1)
                  .every((k) => k.level > outline[j].level),
            ))
        )
          return null;
        const children = outline[i + 1]?.level > h.level;
        return (
          <div
            key={h.id}
            className="outline-item"
            style={{ paddingLeft: (h.level - 1) * 12 }}
          >
            {children && (
              <button
                title="展开或收起"
                onClick={() =>
                  fold(
                    folded.includes(i)
                      ? folded.filter((v) => v !== i)
                      : [...folded, i],
                  )
                }
              >
                {folded.includes(i) ? (
                  <ChevronRight size={14} />
                ) : (
                  <ChevronDown size={14} />
                )}
              </button>
            )}
            <button
              aria-current={h === focus ? "location" : undefined}
              onClick={() => {
                track(h.line);
                jump(h.from);
              }}
            >
              {h.text}
            </button>
          </div>
        );
      })}
    </>
  );
}

function Changes({ before, after }: { before?: Note; after: Note }) {
  const chunks = diffLines(before?.body || "", after.body, { timeout: 500 });
  let old = 0,
    next = 0;
  const fields: Record<Exclude<keyof Note, "body">, string> = {
    title: "标题",
    category: "分类",
    tags: "标签",
    cover: "封面",
    cover_position: "裁切位置",
    summary: "摘要",
    seo_title: "SEO 标题",
    seo_description: "SEO 描述",
    no_index: "禁止收录",
    slug: "永久链接",
    featured: "精选",
    closed: "关闭评论",
    properties: "属性",
  };
  return (
    <div className="changes">
      {Object.entries(fields).map(([key, label]) => {
        const field = key as keyof Note;
        const display = (n?: Note) =>
          field === "properties"
            ? JSON.stringify(userProperties(n?.properties || ""))
            : String(n?.[field] ?? "");
        const a = display(before),
          b = display(after);
        return a !== b ? (
          <p key={key}>
            <b>{label}</b> <del>{a}</del> → <ins>{b || "空"}</ins>
          </p>
        ) : null;
      })}
      {!chunks ? (
        "内容过长，请切换到完整查看"
      ) : (
        <>
          <strong>
            正文{" "}
            <ins>
              +{chunks.reduce((n, c) => n + (c.added ? c.count : 0), 0)}
            </ins>{" "}
            <del>
              −{chunks.reduce((n, c) => n + (c.removed ? c.count : 0), 0)}
            </del>
          </strong>
          {chunks.every((c) => !c.added && !c.removed) ? (
            <p>正文没有变化</p>
          ) : (
            chunks.map((c, i) =>
              c.value
                .replace(/\n$/, "")
                .split("\n")
                .map((line, j) => (
                  <div
                    key={i + "-" + j}
                    className={c.added ? "added" : c.removed ? "removed" : ""}
                  >
                    <span>{c.added ? "" : ++old}</span>
                    <span>{c.removed ? "" : ++next}</span>
                    <span>{c.added ? "+" : c.removed ? "−" : ""}</span>
                    <code>{line}</code>
                  </div>
                )),
            )
          )}
        </>
      )}
    </div>
  );
}
