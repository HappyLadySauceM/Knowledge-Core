"use client";
import { SettingSwitch } from "./ui/setting-switch";
import dynamic from "next/dynamic";
import type { BlockHandle } from "./block-editor";
import { useRouter } from "next/navigation";
import { ArticleSearch } from "./discovery-settings";
import { ask, useTerms } from "./desk-data";
import {
  Sheet,
  SheetTrigger,
  SheetClose,
  SheetContent,
  SheetTitle,
  SheetDescription,
} from "./ui/sheet";
import { Popover } from "radix-ui";
import Image from "next/image";
import { UploadWindow } from "./real/upload-window";
import { useState, useRef, useEffect, useCallback } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import type { Article } from "@/lib/api/types";
import { Summary } from "./agent-settings";
import MarkdownEditor, { type EditorHandle } from "./markdown-editor";
import { Markdown } from "./markdown";
import { AssetPicker } from "./real/files";
import { useGuard } from "./providers";

import { allArticles, originOf } from "@/lib/vault";
import { inspectNote } from "@/lib/headings";
import { VaultDialog } from "./note-import";
import { NoteTools } from "./note-tools";
import { NoteImport, createTerm } from "./note-import";
import { SafeLink as Link } from "./providers";
import { Modal } from "./ui/modal";
import {
  blank,
  userProperties,
  draft,
  type Note,
  exportNote,
  publishAssets,
} from "@/lib/notebook";
import { colorFor } from "@/lib/headings";
import {
  ArrowLeft,
  Blocks,
  BookOpen,
  FileCode2,
  PanelRight,
  ListTree,
  History,
  Link2,
  Ellipsis,
  Maximize,
  Folder,
  Tags,
  AlignLeft,
  Heading2,
  Bold,
  Italic,
  List,
  Quote,
  Code,
  ImagePlus,
  Pencil,
  Upload,
  Trash2,
  SlidersHorizontal,
} from "lucide-react";
const BlockEditor = dynamic(() => import("./block-editor"), {
  ssr: false,
  loading: () => (
    <p className="text-sm text-muted-foreground py-5">正在准备块编辑器…</p>
  ),
});
const root = "/admin/articles";
export function Writer({ id }: { id: string }) {
  const post = useQuery({
    queryKey: ["article", id],
    enabled: id !== "new",
    queryFn: () => api<Article>(root + "/" + id),
  });
  if (id !== "new" && !post.data)
    return post.error ? message(post.error) : "加载中…";
  return <Editor key={id} initial={post.data} />;
}
function Editor({ initial }: { initial?: Article }) {
  const [vaultOpen, vault] = useState(false);
  useEffect(() => {
    function dismiss(e: Event) {
      document
        .querySelectorAll<HTMLDetailsElement>(".note-menu[open]")
        .forEach((m) => {
          if (
            !m.contains(e.target as Node) ||
            (e instanceof KeyboardEvent && e.key === "Escape")
          )
            m.open = false;
        });
    }
    document.addEventListener("pointerdown", dismiss);
    document.addEventListener("focusin", dismiss);
    document.addEventListener("keydown", dismiss);
    return () => {
      document.removeEventListener("pointerdown", dismiss);
      document.removeEventListener("focusin", dismiss);
      document.removeEventListener("keydown", dismiss);
    };
  }, []);
  const router = useRouter();
  const client = useQueryClient();
  const [pendingFiles, openUpload] = useState<{
    files: File[];
    cover: boolean;
  }>();
  const blocks = useRef<BlockHandle>(null);
  const [generation, reset] = useState(0);
  const [uploads, uploading] = useState(0);
  const [mode, view] = useState("blocks"),
    [focus, expand] = useState(false);
  const [post, setPost] = useState(initial),
    [value, set] = useState(() => (initial ? draft(initial) : blank)),
    [base, saved] = useState(value),
    [hint, notify] = useState(""),
    [working, wait] = useState(false),
    [picker, pick] = useState(""),
    ref = useRef<EditorHandle>(null),
    guard = useGuard(),
    lock = useRef(false);
  const terms = useTerms();
  const busy = working || uploads > 0;
  const dirty =
    base !== value &&
    (base.body !== value.body ||
      JSON.stringify(base) !== JSON.stringify(value));
  useEffect(() => {
    guard.setDirty(dirty || busy);
    return () => guard.setDirty(false);
  }, [dirty, busy, guard]);
  function change(p: Partial<typeof blank>) {
    set((old) =>
      Object.entries(p).every(([key, v]) => old[key as keyof typeof old] === v)
        ? old
        : { ...old, ...p },
    );
    notify("");
  }
  const save = useCallback(
    async (publish = false, autosave = false) => {
      if (lock.current || uploads) return;
      if (!value.title.trim()) {
        notify("请填写文章标题");
        return;
      }
      lock.current = true;
      wait(true);
      try {
        let a = post;
        if (dirty || !a || (a.autosave && !autosave && !publish)) {
          const slug = value.slug || "post-" + Date.now();
          a = await api<Article>(root + (post ? "/" + post.id : ""), {
            method: post ? "PATCH" : "POST",
            body: {
              ...value,
              autosave,
              slug,
              expected_revision: post?.revision || 0,
            },
          });
          try {
            sessionStorage.removeItem("note-recovery-" + (post?.id || "new"));
          } catch {
            console.warn("浏览器草稿存储不可用");
          }
          const snapshot = { ...value, slug };
          if (!post)
            window.history.replaceState(null, "", "/admin/posts/" + a.id);
          client.setQueryData(["article", a.id], a);
          setPost(a);
          saved(snapshot);
          set((old) => (old === value ? snapshot : old));
        }
        if (publish) {
          if (!(await publishAssets(value, ask))) {
            notify("已保存");
            return;
          }
          await api(root + "/" + a.id + "/publish", {
            method: "POST",
            body: { expected_revision: a.revision },
          });
          setPost({ ...a, autosave: false, published_revision: a.revision });
        }
        notify(publish ? "已发布" : "已保存");
        void client.invalidateQueries({ queryKey: ["history", a.id] });
      } catch (e) {
        notify(message(e));
      } finally {
        void client.invalidateQueries({
          predicate: ({ queryKey }) =>
            queryKey[0] === "/admin/dashboard" ||
            String(queryKey[0]).startsWith("/admin/articles?") ||
            queryKey[0] === "files",
        });
        lock.current = false;
        wait(false);
      }
    },
    [post, value, dirty, client, uploads],
  );
  useEffect(() => {
    if (
      !dirty ||
      busy ||
      !value.title.trim() ||
      (hint && hint !== "已保存" && hint !== "已发布")
    )
      return;
    const t = setTimeout(() => void save(false, true), 15_000);
    return () => clearTimeout(t);
  }, [dirty, busy, save, value.title, hint]);
  function addFiles(files: FileList, cover = false) {
    if (!busy && files.length) openUpload({ files: Array.from(files), cover });
  }
  const [tab, choose] = useState("大纲"),
    [side, rail] = useState(true),
    [mobile, sheet] = useState(false),
    [wide, width] = useState(false),
    [size, resize] = useState(282);
  const [cursor, point] = useState({ line: 1, col: 1, selected: false }),
    [adding, importing] = useState(false),
    [filter, search] = useState(""),
    [meta, editMeta] = useState(false),
    [custom, properties] = useState(""),
    [error, fail] = useState("");
  const posts = useQuery({
    queryKey: ["note-links"],
    queryFn: allArticles,
  });
  const entries = posts.data || [];
  const cache = "note-recovery-" + (post?.id || "new");
  const [recover, recovery] = useState<Note>();
  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(
        "note-recovery-" + (initial?.id || "new"),
      );
      if (raw) {
        const v = JSON.parse(raw);
        if (v.revision === (initial?.revision || 0))
          requestAnimationFrame(() => recovery(v.value));
      }
    } catch {
      console.warn("浏览器草稿存储不可用");
    }
  }, [initial?.id, initial?.revision]);
  useEffect(() => {
    try {
      if (dirty)
        sessionStorage.setItem(
          cache,
          JSON.stringify({ revision: post?.revision || 0, value }),
        );
      else if (!recover && post?.id !== initial?.id)
        sessionStorage.removeItem(cache);
    } catch {
      console.warn("浏览器草稿存储不可用");
    }
  }, [dirty, value, cache, post, initial, recover]);
  const download = async (n: Note, bundle: boolean) => {
    try {
      await exportNote(n, terms.data || [], bundle);
    } catch (e) {
      notify(message(e));
    }
  };
  const toggleTag = (tag: string) =>
    change({
      tags: value.tags.includes(tag)
        ? value.tags.filter((t) => t !== tag)
        : [...value.tags, tag],
    });
  function jump(offset: number) {
    if (mode === "blocks") {
      sheet(false);
      requestAnimationFrame(() => blocks.current?.jump(offset));
      return;
    }
    if (mode === "preview") {
      const target = inspectNote(value.body).outline.find(
        (h) => h.from === offset,
      );
      if (target) {
        document.getElementById(target.id)?.scrollIntoView({ block: "center" });
        sheet(false);
        return;
      }
      view("edit");
    }
    sheet(false);
    requestAnimationFrame(() => ref.current?.jump(offset));
  }
  const tools = (
    <>
      <div className="tools-tabs">
        {(
          [
            ["大纲", ListTree],
            ["历史版本", History],
            ["资源链接", Link2],
          ] as const
        ).map(([title, Icon]) => (
          <button
            key={title}
            title={title}
            aria-pressed={tab === title}
            onClick={() => choose(title)}
          >
            <Icon size={17} />
            {title}
          </button>
        ))}
      </div>
      <NoteTools
        revision={post?.revision}
        publishedRevision={post?.published_revision}
        tab={tab}
        id={post?.id}
        note={value}
        line={cursor.line}
        posts={entries}
        jump={jump}
        replace={(r, url) => {
          reset((n) => n + 1);
          change({
            body: value.body.slice(0, r.from) + url + value.body.slice(r.to),
          });
          sheet(false);
        }}
        restore={(n) => {
          reset((n) => n + 1);
          change(n);
          sheet(false);
        }}
        download={download}
      />
    </>
  );
  const toolbar = (
    <>
      {(
        [
          ["标题", Heading2, "## ", ""],
          ["加粗", Bold, "**", "**"],
          ["斜体", Italic, "*", "*"],
          ["链接", Link2, "[", "](https://)"],
          ["列表", List, "- ", ""],
          ["引用", Quote, "> ", ""],
          ["代码", Code, "```\n", "\n```"],
        ] as const
      ).map(([label, Icon, before, after]) => (
        <button
          key={label}
          title={label}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => ref.current?.insert(before, after)}
        >
          <Icon size={16} />
        </button>
      ))}
      <button title="插入媒体" onClick={() => pick("file")}>
        <ImagePlus size={17} />
      </button>
    </>
  );
  return (
    <div
      className={
        "writer notebook " +
        (focus ? "focus-mode " : "") +
        (wide ? "expanded" : "")
      }
    >
      <header className="note-top">
        <Link href="/admin/posts" title="全部文章">
          <ArrowLeft size={17} />
        </Link>
        <span className="note-name">{value.title || "新文章"}</span>
        <small role="status" aria-label="保存状态">
          {busy
            ? "处理中…"
            : dirty && !hint
              ? "未保存"
              : post?.autosave && (!hint || hint === "已保存")
                ? "已自动保存"
                : hint || "已保存"}
        </small>
        {hint && hint !== "已保存" && hint !== "已发布" && (
          <button onClick={() => save()}>重试</button>
        )}
        <button
          onClick={() => expand(!focus)}
          title={focus ? "退出专注" : "专注"}
        >
          <Maximize size={16} />
        </button>
        <details className="note-menu">
          <summary title="导入和导出">
            <Ellipsis size={18} />
          </summary>
          <div
            onClick={(e) =>
              e.currentTarget.closest("details")?.removeAttribute("open")
            }
          >
            <button
              disabled={dirty || busy}
              title={dirty ? "请先保存当前草稿" : undefined}
              onClick={() => importing(true)}
            >
              导入 Obsidian 笔记
            </button>
            <button onClick={() => download(value, false)}>
              导出 Markdown
            </button>
            <button onClick={() => download(value, true)}>
              导出 ZIP（含附件）
            </button>
            <button
              disabled={dirty || busy || posts.isPending}
              onClick={() => vault(true)}
            >
              Obsidian 笔记库
            </button>
            <button onClick={() => width(!wide)}>
              {wide ? "标准宽度" : "宽幅写作"}
            </button>
          </div>
        </details>
        <button disabled={busy} onClick={() => save()}>
          保存草稿
        </button>
        <button className="solid" disabled={busy} onClick={() => save(true)}>
          发布文章
        </button>
        <button
          title="切换右侧栏"
          onClick={() =>
            matchMedia("(max-width:1000px)").matches ? sheet(true) : rail(!side)
          }
        >
          <PanelRight size={17} />
        </button>
      </header>
      <div className="note-work">
        <div className="paper-scroll">
          <div className="paper">
            {recover && (
              <div className="bar">
                存在未保存的本地草稿
                <button
                  onClick={() => {
                    reset((n) => n + 1);
                    change(recover);
                    recovery(undefined);
                  }}
                >
                  恢复
                </button>
                <button
                  onClick={() => {
                    sessionStorage.removeItem(cache);
                    recovery(undefined);
                  }}
                >
                  忽略
                </button>
              </div>
            )}
            {post && originOf(post)?.path && (
              <p className="text-sm text-muted-foreground break-all">
                {originOf(post)?.path}
              </p>
            )}
            <div
              className={"drop-cover" + (value.cover ? " has-cover" : "")}
              tabIndex={0}
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault();
                addFiles(e.dataTransfer.files, true);
              }}
              onPaste={(e) => {
                if (e.clipboardData.files.length) e.preventDefault();
                addFiles(e.clipboardData.files, true);
              }}
            >
              {value.cover ? (
                <a
                  href={"/api/v1/admin/files/" + value.cover + "/bytes"}
                  target="_blank"
                  rel="noopener"
                  aria-label="查看封面"
                  className="block cursor-zoom-in"
                >
                  <Image
                    className="cover-preview"
                    loading="eager"
                    src={"/api/v1/admin/files/" + value.cover + "/bytes"}
                    width={1050}
                    height={270}
                    unoptimized
                    alt="文章封面"
                    style={{ objectPosition: value.cover_position || "center" }}
                  />
                </a>
              ) : (
                <small className="cover-tip">拖放或粘贴图片到这里</small>
              )}
              <Popover.Root>
                <Popover.Trigger className="cover-trigger" disabled={busy}>
                  {value.cover ? <Pencil size={15} /> : <ImagePlus size={16} />}
                  {value.cover ? "编辑封面" : "添加封面"}
                </Popover.Trigger>
                <Popover.Portal>
                  <Popover.Content
                    className="cover-panel"
                    align={value.cover ? "end" : "start"}
                    sideOffset={7}
                    collisionPadding={12}
                    aria-label="封面设置"
                  >
                    <Popover.Close onClick={() => pick("cover")}>
                      <ImagePlus size={16} />
                      从媒体库选择
                    </Popover.Close>
                    <Popover.Close
                      onClick={() => openUpload({ files: [], cover: true })}
                    >
                      <Upload size={16} />
                      上传本地图片
                    </Popover.Close>
                    {value.cover && (
                      <>
                        <div role="group" aria-label="封面裁切位置">
                          <span>裁切位置</span>
                          <div>
                            {[
                              ["top", "顶部"],
                              ["", "居中"],
                              ["bottom", "底部"],
                            ].map(([pos, name]) => (
                              <button
                                key={pos}
                                aria-pressed={
                                  (value.cover_position || "") === pos
                                }
                                onClick={() => change({ cover_position: pos })}
                              >
                                {name}
                              </button>
                            ))}
                          </div>
                        </div>
                        <Popover.Close
                          className="text-destructive"
                          onClick={() =>
                            change({ cover: "", cover_position: "" })
                          }
                        >
                          <Trash2 size={16} />
                          移除封面
                        </Popover.Close>
                      </>
                    )}
                  </Popover.Content>
                </Popover.Portal>
              </Popover.Root>
            </div>
            <textarea
              rows={1}
              className="note-title"
              aria-label="文章标题"
              placeholder="文章标题"
              maxLength={200}
              value={value.title}
              onChange={(e) =>
                change({ title: e.target.value.replace(/[\r\n]+/g, " ") })
              }
            />
            <Sheet>
              <SheetTrigger className="property-switch">
                <SlidersHorizontal size={15} />
                文章属性
              </SheetTrigger>
              <SheetContent className="preferences article-settings">
                <header>
                  <SheetTitle>文章属性</SheetTitle>
                  <SheetDescription>
                    修改会同步到当前草稿，发布后对读者生效。
                  </SheetDescription>
                </header>
                <div className="sheet-scroll">
                  <div className="property-lines">
                    <label>
                      <span>
                        <Folder size={15} />
                        分类
                      </span>
                      <select
                        aria-label="分类"
                        value={value.category}
                        onChange={(e) => change({ category: e.target.value })}
                      >
                        <option value="">未分类</option>
                        {terms.data
                          ?.filter((t) => t.kind === "categories")
                          .map((t) => (
                            <option key={t.slug} value={t.slug}>
                              {t.name}
                            </option>
                          ))}
                      </select>
                    </label>
                    <div className="tag-property">
                      <span>
                        <Tags size={15} />
                        标签
                      </span>
                      <div>
                        {value.tags.map((key) => {
                          const t = terms.data?.find(
                            (t) => t.kind === "tags" && t.slug === key,
                          );
                          return (
                            <button
                              key={key}
                              className="note-tag"
                              style={{ color: colorFor(key, t?.color) }}
                              onClick={() => toggleTag(key)}
                            >
                              {t?.name || key} ×
                            </button>
                          );
                        })}
                        <details className="note-menu">
                          <summary>＋ 添加标签</summary>
                          <div>
                            <input
                              placeholder="搜索或新建标签"
                              maxLength={40}
                              value={filter}
                              onChange={(e) => search(e.target.value)}
                            />
                            {terms.data
                              ?.filter(
                                (t) =>
                                  t.kind === "tags" &&
                                  t.name
                                    .toLowerCase()
                                    .includes(filter.toLowerCase()),
                              )
                              .map((t) => (
                                <button
                                  key={t.slug}
                                  aria-pressed={value.tags.includes(t.slug)}
                                  onClick={() => toggleTag(t.slug)}
                                >
                                  {value.tags.includes(t.slug) ? "✓ " : ""}
                                  {t.name}
                                </button>
                              ))}
                            {filter.trim() &&
                              !terms.data?.some(
                                (t) =>
                                  t.kind === "tags" && t.name === filter.trim(),
                              ) && (
                                <button
                                  onClick={async () => {
                                    try {
                                      const key = await createTerm(
                                        "tags",
                                        filter.trim(),
                                      );
                                      await terms.refetch();
                                      toggleTag(key);
                                      search("");
                                    } catch (e) {
                                      notify(message(e));
                                    }
                                  }}
                                >
                                  创建「{filter}」
                                </button>
                              )}
                          </div>
                        </details>
                      </div>
                    </div>
                    <label>
                      <span>
                        <AlignLeft size={15} />
                        摘要
                      </span>
                      <textarea
                        placeholder="为读者写一段简短介绍…"
                        rows={2}
                        maxLength={500}
                        value={value.summary}
                        onChange={(e) => change({ summary: e.target.value })}
                      />
                      <small>{value.summary.length}/500</small>
                    </label>
                    <Summary
                      title={value.title}
                      body={value.body}
                      current={value.summary}
                      apply={(summary) => change({ summary })}
                    />
                    <ArticleSearch value={value} change={change} />
                    <div className="extras">
                      <label>
                        永久链接
                        <input
                          value={value.slug}
                          placeholder="自动生成"
                          onChange={(e) => change({ slug: e.target.value })}
                        />
                      </label>
                      <label>
                        精选顺序
                        <select
                          value={value.featured}
                          onChange={(e) =>
                            change({ featured: +e.target.value })
                          }
                        >
                          {["不精选", "第一位", "第二位", "第三位"].map(
                            (t, i) => (
                              <option key={i} value={i}>
                                {t}
                              </option>
                            ),
                          )}
                        </select>
                      </label>
                      <label>
                        关闭评论
                        <SettingSwitch
                          checked={value.closed}
                          onCheckedChange={(on) => change({ closed: on })}
                        />
                      </label>
                      <button
                        onClick={() => {
                          properties(
                            JSON.stringify(
                              userProperties(value.properties),
                              null,
                              2,
                            ),
                          );
                          fail("");
                          editMeta(true);
                        }}
                      >
                        编辑自定义属性
                      </button>
                    </div>
                  </div>
                </div>
                <footer>
                  <SheetClose className="solid">完成</SheetClose>
                </footer>
              </SheetContent>
            </Sheet>
            <div className="note-format">
              <div className="mode-switch" role="group" aria-label="编辑模式">
                {(
                  [
                    ["blocks", "块编辑", Blocks],
                    ["edit", "Markdown 源码", FileCode2],
                    ["preview", "阅读模式", BookOpen],
                  ] as const
                ).map(([key, label, Icon]) => (
                  <button
                    disabled={uploads > 0}
                    key={key}
                    aria-label={label}
                    aria-pressed={mode === key}
                    onClick={() => view(key)}
                  >
                    <Icon size={15} />
                    {key === "edit"
                      ? "源码"
                      : key === "preview"
                        ? "阅读"
                        : "块编辑"}
                  </button>
                ))}
              </div>
              {mode === "blocks" && (
                <button
                  className="insert-asset"
                  onClick={() => pick("file")}
                  title="插入媒体"
                >
                  <ImagePlus size={16} />
                  媒体
                </button>
              )}
              {mode === "edit" && (
                <div className="source-toolbar">{toolbar}</div>
              )}
            </div>
            {mode === "blocks" && (
              <BlockEditor
                key={generation}
                initial={value.body}
                editorRef={blocks}
                onFiles={addFiles}
                onUpload={(delta) => uploading((n) => n + delta)}
                onChange={(body) => change({ body })}
                onSave={() => save()}
              />
            )}
            {mode !== "blocks" && (
              <div
                className={"note-columns " + mode}
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  if (e.dataTransfer.files.length) {
                    e.preventDefault();
                    addFiles(e.dataTransfer.files);
                  }
                }}
                onPasteCapture={(e) => {
                  if (e.clipboardData.files.length) {
                    e.preventDefault();
                    addFiles(e.clipboardData.files);
                  }
                }}
              >
                <div hidden={mode === "preview"}>
                  {cursor.selected && (
                    <div className="selection-bar">{toolbar}</div>
                  )}
                  <MarkdownEditor
                    value={value.body}
                    editorRef={ref}
                    onChange={(body) => change({ body })}
                    onSave={() => save()}
                    onCursor={(line, col, selected) =>
                      point({ line, col, selected })
                    }
                  />
                </div>
                {mode === "preview" && (
                  <Markdown
                    source={value.body || "还没有正文"}
                    posts={entries}
                  />
                )}
              </div>
            )}
          </div>
        </div>
        {side && !focus && (
          <aside className="note-tools" style={{ width: size }}>
            <button
              className="resize-tools"
              aria-label="调整侧栏宽度"
              onPointerDown={(e) =>
                e.currentTarget.setPointerCapture(e.pointerId)
              }
              onPointerMove={(e) => {
                if (e.currentTarget.hasPointerCapture(e.pointerId))
                  resize(
                    Math.max(240, Math.min(480, window.innerWidth - e.clientX)),
                  );
              }}
              onKeyDown={(e) => {
                if (e.key.startsWith("Arrow"))
                  resize(
                    Math.max(
                      240,
                      Math.min(480, size + (e.key === "ArrowLeft" ? 15 : -15)),
                    ),
                  );
              }}
            />
            {tools}
          </aside>
        )}
      </div>
      <footer className="note-status">
        Markdown {value.body.length} 字 约{" "}
        {Math.max(1, Math.ceil(value.body.length / 450))} 分钟{" "}
        <span>
          {mode === "edit" ? (
            <>
              第 {cursor.line} 行，第 {cursor.col} 列
            </>
          ) : mode === "blocks" ? (
            "输入 / 插入内容 · 选中文字设置格式"
          ) : (
            "阅读模式"
          )}
        </span>
      </footer>
      {mobile && (
        <Sheet open onOpenChange={sheet}>
          <SheetContent className="p-4 pt-14 overflow-y-auto">
            <SheetTitle className="sr-only">文章工具</SheetTitle>
            <SheetDescription className="sr-only">
              查看大纲、历史版本和资源
            </SheetDescription>
            {tools}
          </SheetContent>
        </Sheet>
      )}
      <Modal
        title="自定义属性"
        open={meta}
        description="JSON 对象，保留在修订和导出的 YAML 中。"
        onClose={() => editMeta(false)}
      >
        <textarea
          className="border rounded-lg p-3 font-mono"
          rows={10}
          value={custom}
          onChange={(e) => properties(e.target.value)}
        />
        {error}
        <button
          className="solid"
          onClick={() => {
            try {
              const obj = JSON.parse(custom);
              if (!obj || Array.isArray(obj) || typeof obj !== "object")
                throw Error();
              change({
                properties: JSON.stringify({
                  ...obj,
                  __kcVault: JSON.parse(value.properties || "{}").__kcVault,
                }),
              });
              editMeta(false);
            } catch {
              fail("请输入有效的 JSON 对象");
            }
          }}
        >
          应用属性
        </button>
      </Modal>
      {vaultOpen && <VaultDialog close={() => vault(false)} />}
      {adding && (
        <NoteImport
          posts={entries}
          terms={terms.data || []}
          close={() => importing(false)}
          apply={async (n) => {
            const a = await api<Article>(root, {
              method: "POST",
              body: { ...n, expected_revision: 0 },
            });
            client.setQueryData(["article", a.id], a);
            void client.invalidateQueries({ queryKey: ["/blog/terms"] });
            void client.invalidateQueries({ queryKey: ["note-links"] });
            importing(false);
            router.push("/admin/posts/" + a.id);
          }}
        />
      )}

      {pendingFiles && (
        <UploadWindow
          initial={pendingFiles.files}
          single={pendingFiles.cover}
          kind={pendingFiles.cover ? "image" : "file"}
          onBusy={(b) => uploading(b ? 1 : 0)}
          onClose={() => openUpload(undefined)}
          onSaved={(assets, files) => {
            if (pendingFiles.cover) change({ cover: assets[0].id });
            else if (mode === "blocks")
              blocks.current?.insertMany(assets, files);
            else
              ref.current?.insert(
                assets
                  .map(
                    (a) =>
                      (a.kind === "image" ? "!" : "") +
                      "[" +
                      a.name.replace(/[[\]]/g, "") +
                      "](asset:" +
                      a.id +
                      ")",
                  )
                  .join("\n\n"),
              );
          }}
        />
      )}
      {picker && (
        <AssetPicker
          publicImage={picker === "cover"}
          onClose={() => pick("")}
          onPick={(a) => {
            if (picker === "cover") change({ cover: a.id });
            else if (mode === "blocks") blocks.current?.insert(a);
            else
              ref.current?.insert(
                (a.kind === "image" ? "!" : "") +
                  "[" +
                  a.name +
                  "](asset:" +
                  a.id +
                  ")",
              );
            pick("");
          }}
        />
      )}
    </div>
  );
}
