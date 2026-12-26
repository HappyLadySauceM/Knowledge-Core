"use client";
import { SettingSwitch } from "./ui/setting-switch";

import { useQueryClient } from "@tanstack/react-query";
import { memo, useMemo, useState, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import {
  FileCode2,
  Menu,
  PanelBottom,
  PanelRight,
  Share2,
  Plus,
  Copy,
  Monitor,
  Smartphone,
  History,
  ArrowLeft,
  ArrowUpRight,
} from "lucide-react";
import { builtins, linksPageID, layoutTabs, type LayoutTab } from "@/lib/pages";
import { defaultHero, heroSlug } from "@/lib/home-hero";
import { PageIcon } from "./site-navigation";
import { FriendPage } from "./friends";
import { projectFiles, uploadNoteAsset } from "@/lib/notebook";
import type { Site, Friend, Asset } from "@/lib/api/types";
import { api, message } from "@/lib/api/client";
import type { ManagedPage, PageInput, PageSummary } from "@/lib/api/types";
import { SafeLink as Link, useGuard } from "./providers";
import {
  prefetchSection,
  loadPageForEdit,
  invalidateMedia,
  useData,
  useAction,
  ask,
  LoadingRows,
} from "./desk-data";
import { Button } from "./ui/button";
import { PageContent } from "./page-content";
import dynamic from "next/dynamic";

const MarkdownEditor = dynamic(() => import("./markdown-editor"), {
  loading: () => <p role="status">正在加载编辑器…</p>,
});

const PagePreview = memo(function PagePreview({ page }: { page: PageInput }) {
  const pages = useData<PageSummary[]>(
    "/blog/pages",
    page.format === "hero-link",
  );
  const target =
    page.format === "hero-link" &&
    pages.data?.find((p) => p.id === page.source && p.slug !== heroSlug);
  const linked = useData<PageInput>(
    "/blog/pages/" + (target ? target.slug : ""),
    !!target,
  );
  const display = page.format === "hero-link" ? linked.data : page;
  const show =
    display?.format === "markdown" && display.source.includes("{{friends}}");
  const site = useData<Site>("/blog/site", show);
  const friends = useData<Friend[]>("/blog/links", show);
  if (!display || display.format === "hero-link")
    return (
      <p className="p-4">
        {linked.error
          ? message(linked.error)
          : target
            ? "加载中…"
            : "请选择已发布的页面"}
      </p>
    );
  return (
    <PageContent
      page={display}
      preview
      hero={page.slug === heroSlug}
      friendBlock={
        show && site.data && friends.data ? (
          <div inert>
            <FriendPage
              embedded
              site={site.data}
              friends={friends.data}
              origin={window.location.origin}
            />
          </div>
        ) : undefined
      }
    />
  );
});
const path = "/admin/pages";
const tabIcons = {
  sidebar: PanelRight,
  navigation: Menu,
  footer: PanelBottom,
  social: Share2,
};
const blank: PageInput = {
  title: "",
  slug: "",
  layout: "site",
  format: "markdown",
  source: "",
};
function fields(v: PageInput): PageInput {
  return {
    title: v.title,
    slug: v.slug,
    layout: v.layout,
    format: v.format,
    source: v.source,
    no_index: !!v.no_index,
    seo_title: v.seo_title ?? "",
    seo_description: v.seo_description ?? "",
  };
}

export function PageAdmin({
  id,
  layout,
}: {
  id?: string;
  layout: (tab: LayoutTab) => void;
}) {
  const query = useSearchParams();
  const copy = id === "new" ? query.get("copy") : null;
  const preview = query.get("preview");
  const newHero = id === "new" && !copy && query.get("template") === heroSlug;
  const site = useData<Site>("/admin/site", newHero);
  const source = copy || (id === "new" ? undefined : id);
  const data = useData<ManagedPage>(
    path +
      "/" +
      source +
      (preview ? "?revision=" + encodeURIComponent(preview) : ""),
    !!source,
  );
  if (newHero && !site.data)
    return site.error ? message(site.error) : "正在加载站点…";
  if (!id) return <Directory layout={layout} />;
  if (source && !data.data)
    return data.error ? message(data.error) : "正在加载页面…";
  if (preview && data.data)
    return (
      <section className="panel">
        <div className="row">
          <h1>页面预览 · 修订 {data.data.revision}</h1>
          <a href={path + "/" + id}>返回编辑</a>
        </div>
        <PagePreview page={data.data} />
      </section>
    );
  return (
    <Editor
      key={id + copy + newHero}
      template={
        newHero && site.data
          ? defaultHero(site.data.title, site.data.subtitle)
          : blank
      }
      initial={id === "new" ? undefined : data.data}
      copy={copy ? data.data : undefined}
    />
  );
}

function Directory({ layout }: { layout: (tab: LayoutTab) => void }) {
  const query = useData<ManagedPage[]>(path);
  const client = useQueryClient();
  const [q, set] = useState("");
  const matches = (s: string) =>
    s.toLowerCase().includes(q.trim().toLowerCase());
  const system = builtins.filter(
    ([name, url]) =>
      !["/rss.xml", "/sitemap.xml"].includes(url) && matches(name + url),
  );
  const hero = query.data?.find((p) => p.slug === heroSlug);
  const example = query.data?.find((p) => p.id === linksPageID);
  const pages = query.data
    ?.filter((p) => p.id !== linksPageID)
    .filter((p) => matches(p.title + " " + p.slug));
  return (
    <>
      <div className="row">
        <div>
          <h1>页面管理</h1>
          <small>管理站内页面、导航、侧栏与页脚。</small>
        </div>
        <Link className="solid" href={path + "/new"}>
          <Plus size={16} />
          新建页面
        </Link>
      </div>
      <div className="bar">
        {(Object.keys(layoutTabs) as LayoutTab[]).map((t) => {
          const Icon = tabIcons[t];
          return (
            <Button key={t} variant="outline" onClick={() => layout(t)}>
              <Icon size={16} />
              {layoutTabs[t]}
            </Button>
          );
        })}
      </div>
      <div className="bar">
        <input
          placeholder="搜索页面标题或别名"
          value={q}
          onChange={(e) => set(e.target.value)}
        />
        <small>{(pages?.length ?? 0) + system.length} 个页面</small>
      </div>
      {system.length > 0 && (
        <section className="mb-7 grid gap-3">
          <h2>内置页面</h2>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {system.map(([title, url]) => (
              <div
                key={url}
                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4"
              >
                <div className="flex items-center gap-3">
                  <span className="rounded-xl bg-primary/10 p-2.5 text-primary">
                    <PageIcon url={url} size={18} />
                  </span>
                  <div>
                    <strong>{title}</strong>
                    <small className="ml-2">{url}</small>
                    {url === "/links" && (
                      <small className="block text-primary">
                        页面示例 ·{" "}
                        {example
                          ? example.revision === example.published_revision
                            ? "已发布"
                            : "有草稿"
                          : "默认版本"}
                      </small>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-3 text-sm text-primary">
                  {url === "/" && query.data && (
                    <Link
                      onNavigate={() => {
                        if (hero) loadPageForEdit(client, hero.id);
                      }}
                      href={
                        path + "/" + (hero?.id ?? "new?template=" + heroSlug)
                      }
                    >
                      编辑首页大屏
                    </Link>
                  )}
                  {url === "/links" && (
                    <>
                      <Link
                        onNavigate={() => loadPageForEdit(client, linksPageID)}
                        href={path + "/new?copy=" + linksPageID}
                      >
                        复制
                      </Link>
                      <Link
                        onNavigate={() => loadPageForEdit(client, linksPageID)}
                        href={path + "/" + linksPageID}
                      >
                        编辑示例
                      </Link>
                    </>
                  )}
                  <a href={url} target="_blank" rel="noopener">
                    访问 ↗
                  </a>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
      <h2>自定义页面</h2>
      {query.error ? (
        message(query.error)
      ) : !pages ? (
        <LoadingRows label="正在加载页面…" />
      ) : !pages.length ? (
        <div className="panel empty">
          {q
            ? "暂无匹配的自定义页面"
            : "暂无自定义页面，可新建页面或复制友链示例。"}
        </div>
      ) : (
        <div className="panel divide-y">
          {pages.map((p) => (
            <div className="flex flex-wrap items-center gap-4 py-4" key={p.id}>
              <span className="rounded-xl bg-primary/10 p-3 text-primary">
                <FileCode2 size={20} />
              </span>
              <Link
                onNavigate={() => loadPageForEdit(client, p.id)}
                href={path + "/" + p.id}
                className="grid min-w-0 flex-1 basis-44 gap-1 wrap-anywhere"
              >
                <strong>{p.title}</strong>
                <small>
                  /pages/{p.slug} · {p.format.toUpperCase()} · 修订 {p.revision}
                </small>
              </Link>
              <span
                className={
                  "stage " +
                  (p.published_revision === p.revision
                    ? "online"
                    : p.published_revision
                      ? "updated"
                      : "")
                }
              >
                {!p.published_revision
                  ? "草稿"
                  : p.published_revision === p.revision
                    ? "已发布"
                    : "有更新"}
              </span>
              <div className="flex flex-wrap items-center gap-4 text-sm text-primary">
                {p.published_revision === p.revision && (
                  <a href={"/pages/" + p.slug} target="_blank" rel="noopener">
                    访问 <ArrowUpRight className="inline" size={14} />
                  </a>
                )}
                {p.format !== "hero-link" && (
                  <Link
                    onNavigate={() => loadPageForEdit(client, p.id)}
                    href={path + "/new?copy=" + p.id}
                  >
                    <Copy size={14} className="inline" /> 复制
                  </Link>
                )}
                <Link
                  onNavigate={() => loadPageForEdit(client, p.id)}
                  href={path + "/" + p.id}
                >
                  编辑
                </Link>
              </div>
            </div>
          ))}
        </div>
      )}
    </>
  );
}

function Editor({
  template,
  initial,
  copy,
}: {
  template: PageInput;
  initial?: ManagedPage;
  copy?: PageInput;
}) {
  const router = useRouter(),
    guard = useGuard();
  const [saved, save] = useState(initial);
  const builtin = saved?.id === linksPageID;
  const [v, set] = useState<PageInput>(() =>
    initial
      ? fields(initial)
      : copy
        ? { ...fields(copy), title: copy.title + " 副本", slug: "" }
        : template,
  );
  const [mobile, phone] = useState(false),
    [history, toggle] = useState(false);
  const [preview, show] = useState(v);
  const pages = useData<PageSummary[]>("/blog/pages", v.format === "hero-link");
  const bundle = useData<Asset>(
    "/admin/files/" + (v.format === "bundle" ? v.source.slice(6) : ""),
    v.format === "bundle" && !!v.source,
  );
  const sources = useRef({ code: "", bundle: "", "hero-link": "" });
  const { run, busy, notice } = useAction(false);
  const client = useQueryClient();
  const bytes = useMemo(() => new Blob([v.source]).size, [v.source]);
  function syncPage(row: ManagedPage, action: string) {
    const detail = path + "/" + row.id;
    const removed = action === "delete";
    const key = [detail];
    void client.cancelQueries({ queryKey: key });
    if (removed) client.removeQueries({ queryKey: key });
    else client.setQueryData(key, row);
    void client.cancelQueries({ queryKey: [path] });
    client.setQueryData<ManagedPage[]>([path], (old) => {
      if (!old) return old;
      const rest = old.filter((item) => item.id !== row.id);
      return removed ? rest : [{ ...row, source: "" }, ...rest];
    });
    const published = action === "publish" || action === "unpublish" || removed;
    void client.invalidateQueries({
      predicate: ({ queryKey }) => {
        const url = String(queryKey[0]);
        return (
          url === path ||
          url.startsWith(detail + "/") ||
          (published &&
            (url === "/blog/pages" || url.startsWith("/blog/pages/")))
        );
      },
    });
  }
  const form = useRef<HTMLFormElement>(null);
  const current = fields(v);
  const original = fields(saved ?? blank);
  const dirty = (Object.keys(current) as (keyof PageInput)[]).some(
    (key) => current[key] !== original[key],
  );
  const base = path + "/" + saved?.id;
  const revisions = useData<PageSummary[]>(
    base + "/revisions",
    history && !!saved,
  );
  useEffect(() => {
    const t = setTimeout(() => show(v), 350);
    return () => clearTimeout(t);
  }, [v]);
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [guard, dirty]);
  function change(p: Partial<PageInput>) {
    set({ ...v, ...p });
  }
  function submit() {
    if (!form.current?.reportValidity() || busy || !dirty) return;
    run(async () => {
      const row = await api<ManagedPage>(saved ? base : path, {
        method: saved ? "PUT" : "POST",
        body: { ...fields(v), version: saved?.version },
      });
      syncPage(row, "save");
      guard.setDirty(false);
      if (!saved) {
        router.replace(path + "/" + row.id);
      }
      save(row);
      set(fields(row));
    });
  }
  async function action(
    name: "publish" | "unpublish" | "delete" | "restore" | "reset",
    revision?: number,
  ) {
    if (!saved || dirty || busy) return;
    if (
      name !== "publish" &&
      !(await ask(
        {
          reset: "将默认友链示例恢复为新草稿？发布后才会替换线上内容。",
          unpublish:
            saved.slug === heroSlug
              ? "撤回后首页和分类页将恢复默认大屏。"
              : builtin
                ? "撤回后 /links 将展示默认示例。"
                : "撤回后，导航和页脚中的关联入口将隐藏。",
          delete: "永久删除页面及所有修订？请先解除站点绑定。",
          restore: "将修订 " + revision + " 恢复为新草稿？线上页面保持不变。",
        }[name],
      ))
    )
      return;
    if (name === "publish" && saved.format === "bundle") {
      if (!bundle.data) return;
      if (
        bundle.data.visibility === "private" &&
        !(await ask(
          "发布会公开整个项目 ZIP，撤回页面后附件仍可下载。请确认包内不含密钥、私有数据或不应公开的源码。",
        ))
      )
        return;
    }
    run(async () => {
      if (
        name === "publish" &&
        saved.format === "bundle" &&
        bundle.data?.visibility === "private"
      ) {
        await api("/admin/files/" + bundle.data.id, {
          method: "PATCH",
          body: {
            visibility: "public",
            expected_generation: bundle.data.generation,
          },
        });
        void invalidateMedia(client);
        void client.invalidateQueries({
          queryKey: ["/admin/files/" + bundle.data.id],
        });
      }
      const row = await api<ManagedPage>(
        name === "delete" ? base : base + "/" + name,
        {
          method: name === "delete" ? "DELETE" : "POST",
          body: { version: saved.version, revision },
        },
      );
      syncPage(row, name);
      if (name === "delete") {
        router.replace(path);
        return;
      }
      save(row);
      set(fields(row));
    });
  }
  return (
    <>
      <div className="row flex-wrap gap-3">
        <div className="flex items-center gap-3">
          <Link
            href={path}
            onNavigate={() => prefetchSection(client, "pages")}
            aria-label="返回页面管理"
          >
            <ArrowLeft size={20} />
          </Link>
          <h1>{saved ? "编辑页面" : "新建页面"}</h1>
          <small>
            {dirty ? "未保存" : saved ? "修订 " + saved.revision : "草稿"}
          </small>
        </div>
        <div className="flex flex-wrap gap-2">
          {builtin && (
            <Button
              variant="outline"
              disabled={busy || dirty}
              onClick={() => action("reset")}
            >
              恢复默认示例
            </Button>
          )}
          {!!saved?.revision && (
            <Button variant="outline" onClick={() => toggle(!history)}>
              <History />
              历史版本
            </Button>
          )}
          <Button
            variant="outline"
            disabled={busy || !dirty || !v.source.trim()}
            onClick={submit}
          >
            保存草稿
          </Button>
          <Button
            disabled={
              !saved?.revision ||
              dirty ||
              busy ||
              (saved.format === "bundle" && !bundle.data) ||
              saved.published_revision === saved.revision
            }
            onClick={() => action("publish", saved?.revision)}
          >
            {saved?.published_revision === saved?.revision && saved?.revision
              ? "已发布"
              : "发布页面"}
          </Button>
        </div>
      </div>
      {notice}
      {history && (
        <div className="panel grid gap-2">
          {revisions.error
            ? message(revisions.error)
            : revisions.data?.map((r) => (
                <div key={r.revision} className="row flex-wrap gap-2">
                  <a
                    href={base + "?preview=" + r.revision}
                    target="_blank"
                    rel="noopener"
                  >
                    修订 {r.revision} · {r.title} ↗
                  </a>
                  <small>
                    {new Date(r.created_at).toLocaleString()}{" "}
                    {r.revision === saved?.published_revision ? "· 已发布" : ""}
                  </small>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy || dirty || r.revision === saved?.revision}
                    onClick={() => action("restore", r.revision)}
                  >
                    恢复为草稿
                  </Button>
                </div>
              ))}
        </div>
      )}
      <form
        ref={form}
        className="panel"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <fieldset className="fields page-properties" disabled={busy}>
          <label>
            页面标题
            <input
              required
              maxLength={200}
              value={v.title}
              onChange={(e) => change({ title: e.target.value })}
            />
          </label>
          <label>
            访问别名
            <input
              required
              pattern="[a-z0-9][a-z0-9\-]{0,99}"
              placeholder="例如 portfolio"
              readOnly={
                builtin ||
                saved?.slug === heroSlug ||
                template.slug === heroSlug
              }
              value={builtin ? "/links" : v.slug}
              onChange={(e) => change({ slug: e.target.value })}
            />
          </label>
          <label>
            内容格式
            <select
              value={v.format}
              onChange={(e) => {
                const format = e.target.value as PageInput["format"];
                const slot = (kind: PageInput["format"]) =>
                  kind === "html" || kind === "markdown" ? "code" : kind;
                sources.current[slot(v.format)] = v.source;
                change({ format, source: sources.current[slot(format)] ?? "" });
              }}
            >
              <option value="markdown">Markdown</option>
              <option value="html">HTML</option>
              <option value="bundle">H5 / WASM 项目（ZIP）</option>
              {v.slug === heroSlug && (
                <option value="hero-link">引用已发布页面</option>
              )}
            </select>
          </label>
          <label>
            页面布局
            <select
              value={v.layout}
              onChange={(e) =>
                change({ layout: e.target.value as PageInput["layout"] })
              }
            >
              <option value="site">站点布局</option>
              <option value="standalone">独立布局</option>
            </select>
          </label>
        </fieldset>
        {v.slug === heroSlug && (
          <p className="mt-4 text-sm text-muted-foreground">
            发布后替换首页和分类页的首屏，撤回后恢复默认样式。导航和下滑箭头会覆盖画面，请将交互控件放在中间区域。页面布局仅影响独立访问。
          </p>
        )}
        <details className="mt-4">
          <summary className="cursor-pointer text-sm text-muted-foreground">
            搜索优化 · {builtin ? "/links" : "/pages/" + v.slug}
          </summary>
          <div className="fields page-properties">
            <label>
              <SettingSwitch
                checked={!v.no_index}
                disabled={busy}
                onCheckedChange={(on) => change({ no_index: !on })}
              />
              允许搜索引擎收录
            </label>
            <label>
              SEO 标题
              <input
                maxLength={200}
                value={v.seo_title ?? ""}
                disabled={busy}
                onChange={(e) => change({ seo_title: e.target.value })}
              />
            </label>
            <label>
              SEO 描述
              <input
                maxLength={2000}
                value={v.seo_description ?? ""}
                disabled={busy}
                onChange={(e) => change({ seo_description: e.target.value })}
              />
            </label>
          </div>
        </details>
      </form>
      <div className="grid min-w-0 gap-4 xl:grid-cols-2">
        <section className="panel min-w-0">
          {v.format === "bundle" ? (
            <>
              <h2>H5 / WASM 项目</h2>
              <p className="my-3 text-sm text-muted-foreground">
                上传包含 index.html 的静态构建目录 ZIP，最大 20
                MiB。请将脚本、样式和 WASM
                等资源一起打包，使用相对路径。沙箱不支持外部网络请求。
              </p>
              <label>
                上传项目 ZIP
                <input
                  disabled={busy}
                  type="file"
                  accept=".zip,application/zip"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (!file) return;
                    run(async () => {
                      await projectFiles(file);
                      const asset = await uploadNoteAsset(file);
                      change({ source: "asset:" + asset.id });
                      void invalidateMedia(client);
                    });
                  }}
                />
              </label>
              {bundle.data && (
                <p className="mt-4">
                  {bundle.data.name} ·{" "}
                  {bundle.data.visibility === "private" ? "私有" : "公开"}
                </p>
              )}
              {bundle.error && <p role="alert">{message(bundle.error)}</p>}
            </>
          ) : v.format === "hero-link" ? (
            <>
              <label>
                大屏来源
                <select
                  value={v.source}
                  disabled={busy}
                  onChange={(e) => change({ source: e.target.value })}
                >
                  <option value="">选择已发布页面</option>
                  {pages.data
                    ?.filter((p) => p.slug !== heroSlug && p.slug !== "_links")
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.title} · {p.slug}
                      </option>
                    ))}
                </select>
              </label>
              <p className="my-3 text-sm text-muted-foreground">
                始终展示来源页面最新发布的版本。来源撤回或删除后恢复默认大屏。
              </p>
              {pages.error && <p role="alert">{message(pages.error)}</p>}
            </>
          ) : (
            <>
              <div className="row">
                <h2>页面源码</h2>
                <small>{bytes.toLocaleString()} / 524,288 字节</small>
              </div>
              <p className="my-3 text-sm text-muted-foreground">
                {v.format === "html"
                  ? "支持内联样式、脚本和 WebAssembly。页面在沙箱中运行，可通过 asset:附件ID 引用公开媒体。"
                  : "单独一行写入 {{friends}} 可嵌入实时友链和申请表单。"}
              </p>
              <div
                inert={busy}
                className="flex h-[60dvh] overflow-hidden rounded-xl border"
              >
                <MarkdownEditor
                  key={v.format}
                  language={v.format}
                  editorRef={null}
                  value={v.source}
                  onSave={submit}
                  onChange={(source) => change({ source })}
                />
              </div>
            </>
          )}
        </section>
        <section className="panel min-w-0">
          <div className="row">
            <h2>实时预览</h2>
            <div className="flex gap-1">
              {[false, true].map((m) => (
                <Button
                  key={String(m)}
                  aria-label={m ? "手机预览" : "桌面预览"}
                  aria-pressed={mobile === m}
                  variant={mobile === m ? "secondary" : "ghost"}
                  size="icon"
                  onClick={() => phone(m)}
                >
                  {m ? <Smartphone /> : <Monitor />}
                </Button>
              ))}
            </div>
          </div>
          <div
            className="journal mx-auto mt-3 max-h-[65dvh] overflow-auto rounded-xl border"
            style={{
              minHeight: 0,
              maxWidth: mobile ? 375 : "100%",
              padding: 0,
            }}
          >
            <PagePreview page={preview} />
          </div>
        </section>
      </div>
      {saved && (
        <div className="row flex-wrap gap-2">
          <small>
            {builtin
              ? "固定路径 /links，撤回后展示默认示例。"
              : "已发布页面可在页面管理中绑定。删除前请撤回并解除绑定。"}
          </small>
          {saved.published_revision ? (
            <Button
              disabled={busy || dirty}
              variant="outline"
              onClick={() => action("unpublish")}
            >
              撤回页面
            </Button>
          ) : builtin ? null : (
            <Button
              disabled={busy || dirty}
              variant="destructive"
              onClick={() => action("delete")}
            >
              删除页面
            </Button>
          )}
        </div>
      )}
    </>
  );
}
