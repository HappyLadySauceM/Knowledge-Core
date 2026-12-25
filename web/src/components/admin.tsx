"use client";
import { SettingSwitch } from "./ui/setting-switch";
import { Avatar } from "./profile-card";
import { AccountDrawer } from "./reader";
import { usePublicProfile } from "./profile-hover";
import { ReaderAdmin } from "./reader-admin";
import { Users, Link2 } from "lucide-react";
import { FriendAdmin } from "./friends";
import { SocialEditor, FooterEditor, BottomEditor } from "./footer-editor";
import type { Friend } from "@/lib/api/types";
import { useState, useEffect, useRef } from "react";
import {
  RefreshCw,
  Sparkles,
  LayoutGrid,
  ChartNoAxesCombined,
  FileText,
  Folder,
  Tags,
  MessageSquare,
  Images,
  Settings as SettingsIcon,
  ArrowUpRight,
  LogOut,
} from "lucide-react";
import { Button } from "./ui/button";
import { SecurityAdmin, AccessSettings } from "./security-admin";
import { ShieldCheck } from "lucide-react";
import { api, message } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import type { Article, Site } from "@/lib/api/types";
import { SafeLink as Link, useGuard } from "./providers";
import { ThemeToggle } from "./theme-toggle";
import { Files, AssetPicker } from "./real/files";
import {
  DiscoveryFields,
  DiscoveryPreview,
  SearchPreview,
} from "./discovery-settings";
import { SiteFooter } from "./site-footer";
import { SiteNavigation } from "./site-navigation";
import { PageAdmin } from "./page-admin";
import {
  publishedSite,
  layoutTabs,
  type LayoutTab,
  sitePayload,
} from "@/lib/pages";
import type { PageSummary } from "@/lib/api/types";
import { NavigationEditor } from "./footer-editor";
import dynamic from "next/dynamic";
import { UpdateSettings } from "./update-settings";
import { AgentSettings } from "./agent-settings";
const sections: Record<string, string> = {
  "": "工作台",
  posts: "内容管理",
  settings: "系统设置",
};
const Writer = dynamic(() => import("./writer").then((m) => m.Writer), {
  loading: () => <p role="status">正在加载编辑器…</p>,
});
const nav = [
  ["", "控制台", LayoutGrid],
  ["calls", "调用详情", ChartNoAxesCombined],
  ["posts", "全部文章", FileText],
  ["pages", "页面管理", Layers],
  ["categories", "分类管理", Folder],
  ["tags", "标签管理", Tags],
  ["comments", "评论管理", MessageSquare],
  ["media", "媒体库", Images],
  ["links", "友链管理", Link2],
  ["users", "用户管理", Users],
  ["settings", "站点设置", SettingsIcon],
  ["security", "安全管理", ShieldCheck],
  ["ai", "AI 与 MCP", Sparkles],
  ["updates", "系统更新", RefreshCw],
] as const;
import { CallDetails } from "./call-details";
import { DeskHeading } from "./desk-heading";
import { Overview } from "./overview";
import { Articles, Terms, Comments } from "./management";
import { useQueryClient } from "@tanstack/react-query";
import { ask, useAction, useData, prefetchSection } from "./desk-data";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import { Modal } from "./ui/modal";
import {
  Search,
  PanelLeft,
  Layers,
  RotateCcw,
  Globe,
  X,
  ImageIcon,
} from "lucide-react";
import { useRouter } from "next/navigation";
import Image from "next/image";
import { file } from "./blog-home";
import { brandForeground } from "@/lib/brand";
type Preferences = LayoutTab | "updates";
type OpenPreferences = (page: Preferences) => void;
function Commands({ show }: { show: OpenPreferences }) {
  const [open, set] = useState(false),
    [q, search] = useState("");
  const results = useData<{ rows: Article[] }>(
    "/admin/articles?page=1&limit=5&q=" + encodeURIComponent(q),
    open,
  );
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        !document.querySelector('[role="dialog"]') &&
        (e.metaKey || e.ctrlKey) &&
        e.key.toLowerCase() === "k"
      ) {
        e.preventDefault();
        set(true);
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  return (
    <>
      <button
        aria-label="搜索文章或页面"
        className="command"
        onClick={() => set(true)}
      >
        <Search size={16} />
        <span>搜索文章或页面</span>
        <kbd>Ctrl K</kbd>
      </button>
      <Modal
        open={open}
        title="快速访问"
        description="按标题搜索文章，或跳转到管理页面。"
        onClose={() => set(false)}
      >
        <input
          placeholder="搜索…"
          className="headline"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
        <div className="commands">
          {nav
            .filter(([, name]) => name.toLowerCase().includes(q.toLowerCase()))
            .map(([path, name, Icon]) => (
              <Link
                onClick={(event) => {
                  set(false);
                  if (path === "updates") {
                    event.preventDefault();
                    show(path);
                  }
                }}
                key={path}
                href={"/admin/" + path}
              >
                <Icon size={16} />
                {name}
              </Link>
            ))}
          {results.data?.rows.map((a) => (
            <Link
              key={a.id}
              onClick={() => set(false)}
              href={"/admin/posts/" + a.id}
            >
              <FileText size={16} />
              {a.title}
            </Link>
          ))}
        </div>
      </Modal>
    </>
  );
}
export function Admin({ section, id }: { section: string; id?: string }) {
  const [folded, fold] = useState(
      Boolean(id) && section !== "ai" && section !== "calls",
    ),
    [open, set] = useState(false),
    [error, fail] = useState(""),
    session = useSession(),
    guard = useGuard();
  const direct = section === "updates";
  const [drawer, display] = useState<Preferences | null>(
    direct ? section : null,
  );
  const client = useQueryClient();
  const router = useRouter();
  const opener = useRef<HTMLElement | null>(null);
  function show(page: Preferences) {
    opener.current = document.activeElement as HTMLElement;
    set(false);
    display(page);
  }
  function close() {
    display(null);
    if (direct) router.replace("/admin");
  }
  const key = direct ? "" : section;
  const title =
    section === "calls" && id === "mcp"
      ? "MCP 调用记录"
      : section === "pages" && id
        ? "编辑页面"
        : section === "posts" && id
          ? id === "new"
            ? "写文章"
            : "编辑文章"
          : nav.find((n) => n[0] === key)?.[1];
  useEffect(() => {
    const expire = () =>
      location.replace("/login?next=" + encodeURIComponent(location.pathname));
    window.addEventListener("session-expired", expire);
    return () => window.removeEventListener("session-expired", expire);
  }, []);
  async function logout() {
    if (!guard.canLeave() && !(await guard.confirmLeave())) return;
    try {
      await api("/auth/logout", { method: "POST" });
      location.replace("/login");
    } catch (e) {
      fail(message(e));
    }
  }
  const username = session.data?.username || "站主";
  const publicUser = usePublicProfile(session.data?.username).data;
  const portrait = (
    <Avatar
      size={32}
      name={publicUser?.display_name || username}
      src={publicUser?.avatar}
    />
  );
  const sidebar = (
    <div className="sidebar">
      <Link href="/admin" className="desk-brand">
        <Layers />
        <span>
          博客管理<small>KnowledgeCore</small>
        </span>
      </Link>
      <nav>
        {nav.map(([path, name, Icon]) => (
          <div key={path}>
            {sections[path] && <p>{sections[path]}</p>}
            <Link
              title={name}
              onNavigate={() => prefetchSection(client, path)}
              aria-current={path === key ? "page" : undefined}
              href={"/admin" + (path ? "/" + path : "")}
              onClick={(event) => {
                set(false);
                if (path === "updates") {
                  event.preventDefault();
                  show(path);
                }
              }}
            >
              <Icon size={17} />
              <span>{name}</span>
            </Link>
          </div>
        ))}
      </nav>
      <AccountDrawer>
        <button
          type="button"
          className="identity"
          aria-label={"个人中心 · " + username}
        >
          {portrait}
          <span>
            {username}
            <small>站点管理员</small>
          </span>
        </button>
      </AccountDrawer>
    </div>
  );
  return (
    <div className={"desk " + (folded ? "folded" : "")}>
      <aside>{sidebar}</aside>
      <Sheet open={open} onOpenChange={set}>
        <SheetContent side="left" className="w-64">
          <SheetTitle className="sr-only">后台导航</SheetTitle>
          <SheetDescription className="sr-only">管理页面</SheetDescription>
          {sidebar}
        </SheetContent>
      </Sheet>
      <div className="desk-body">
        <header>
          <button
            aria-label="切换侧栏"
            onClick={() =>
              matchMedia("(max-width:760px)").matches
                ? set(true)
                : fold(!folded)
            }
          >
            <PanelLeft size={18} />
          </button>
          <b>{title}</b>
          <span className="grow" />
          <Commands show={show} />
          <Link href="/" target="_blank" title="查看博客">
            <ArrowUpRight size={18} />
          </Link>
          <ThemeToggle />
          <AccountDrawer>
            <button
              type="button"
              aria-label={"个人中心 · " + username}
              className="account-portrait"
            >
              {portrait}
            </button>
          </AccountDrawer>
          <button title="退出登录" onClick={logout}>
            <LogOut size={17} />
          </button>
        </header>
        <main className="workspace-content">
          {error && <p role="alert">{error}</p>}
          {section === "settings" || section === "ai" ? (
            <PreferencesPage
              page={
                section === "settings"
                  ? "settings"
                  : id === "mcp"
                    ? "mcp"
                    : "ai"
              }
            />
          ) : section === "security" ? (
            <SecurityAdmin />
          ) : section === "calls" ? (
            <CallDetails mcpOnly={id === "mcp"} />
          ) : section === "pages" ? (
            <PageAdmin id={id} layout={show} />
          ) : section === "users" ? (
            <ReaderAdmin />
          ) : section === "links" ? (
            <FriendAdmin />
          ) : section === "media" ? (
            <Files />
          ) : section === "posts" ? (
            id ? (
              <Writer id={id} />
            ) : (
              <Articles />
            )
          ) : section === "comments" ? (
            <Comments />
          ) : section === "tags" || section === "categories" ? (
            <Terms kind={section} />
          ) : (
            <Overview />
          )}
        </main>
        {drawer && (
          <PreferencesDrawer
            page={drawer}
            close={close}
            restore={() => {
              const target = opener.current;
              if (target?.isConnected && target !== document.body)
                target.focus();
              else
                document
                  .querySelector<HTMLButtonElement>(
                    ".desk-body > header button",
                  )
                  ?.focus();
            }}
          />
        )}
      </div>
    </div>
  );
}
type MarkChanged = (changed: boolean) => void;
function PreferencesPage({ page }: { page: "settings" | "ai" | "mcp" }) {
  const guard = useGuard();
  useEffect(() => () => guard.setDirty(false), [guard]);
  const site = page === "settings";
  return (
    <div className="preferences settings-page config-page">
      <DeskHeading
        title={
          site ? (
            <>
              <SettingsIcon />
              站点设置
            </>
          ) : (
            <>
              <Sparkles />
              AI 与 MCP
            </>
          )
        }
        description={
          site
            ? "管理站点信息、外观、搜索展示与用户接入"
            : "配置模型服务、站内 AI 功能与远程工具权限"
        }
      >
        {!site && (
          <Link
            className="solid"
            href={page === "mcp" ? "/admin/calls/mcp" : "/admin/calls"}
          >
            {page === "mcp" ? "查看 MCP 调用记录" : "查看调用详情"}
            <ArrowUpRight size={16} />
          </Link>
        )}
      </DeskHeading>
      {site ? (
        <SettingsPage mark={(dirty) => guard.setDirty(dirty)} />
      ) : (
        <>
          <nav aria-label="AI 与 MCP" className="flex flex-wrap gap-2">
            {(["ai", "mcp"] as const).map((tab) => (
              <Button
                key={tab}
                asChild
                variant={page === tab ? "default" : "outline"}
              >
                <Link
                  href={tab === "ai" ? "/admin/ai" : "/admin/ai/mcp"}
                  aria-current={page === tab ? "page" : undefined}
                >
                  {tab === "ai" ? "AI 设置" : "MCP 接入"}
                </Link>
              </Button>
            ))}
          </nav>
          <AgentSettings page={page} mark={(dirty) => guard.setDirty(dirty)} />
        </>
      )}
    </div>
  );
}
function PreferencesDrawer({
  page,
  close,
  restore,
}: {
  page: Preferences;
  close: () => void;
  restore: () => void;
}) {
  const [dirty, mark] = useState(false);
  const guard = useGuard();
  useEffect(() => {
    guard.setDirty(dirty, "preferences");
    return () => guard.setDirty(false, "preferences");
  }, [dirty, guard]);
  async function dismiss() {
    if (dirty && !(await ask("有未保存的设置，确定放弃修改吗？"))) return;
    close();
  }
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) void dismiss();
      }}
    >
      <SheetContent
        className={
          page === "updates"
            ? "preferences agent-settings"
            : "preferences site-settings"
        }
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          restore();
        }}
      >
        <header>
          <SheetTitle>
            {page === "updates" ? "系统更新" : "全站布局"}
          </SheetTitle>
          <SheetDescription>
            {page === "updates"
              ? "查看当前版本和稳定版发布记录"
              : "调整栏目、页面链接与展示顺序"}
          </SheetDescription>
        </header>
        {page === "updates" ? (
          <UpdateSettings />
        ) : (
          <SettingsPage layout={page} mark={mark} dismiss={dismiss} />
        )}
      </SheetContent>
    </Sheet>
  );
}
const defaultBrand = "#425aef";
type SettingsControls = {
  layout?: LayoutTab;
  mark: MarkChanged;
  dismiss?: () => void;
};
function SettingsPage(props: SettingsControls) {
  const site = useData<Site>("/admin/site");
  if (!site.data) return site.error ? message(site.error) : "加载中…";
  return <Settings {...props} site={site.data} />;
}
function Settings({
  site,
  mark,
  dismiss,
  layout,
}: SettingsControls & { site: Site }) {
  const pages = useData<PageSummary[]>("/blog/pages", !!layout);
  const [tab, set] = useState(
    layout ? { navigation: 6, footer: 4, social: 5 }[layout] : 0,
  );
  const [draft, update] = useState<{ base: Site; value: Site } | null>(null);
  const [accessDirty, setAccessDirty] = useState(false);
  const v = draft?.value ?? site;
  const { busy, run, notice } = useAction();
  function change(values: Partial<Site>) {
    const base = draft?.base ?? site;
    const value = { ...v, ...values };
    const dirty = (Object.keys(value) as (keyof Site)[]).some(
      (key) => value[key] !== base[key],
    );
    update(dirty ? { base, value } : null);
    mark(dirty);
  }
  const groups = [
    [
      ["title", "站点名称"],
      ["description", "首页简介"],
      ["announcement", "公告"],
      ["slogan", "首页标语"],
      ["subtitle", "副标题"],
      ["founded_on", "建站日期"],
    ],
    [
      ["nickname", "昵称"],
      ["bio", "简介"],
      ["github", "GitHub"],
      ["website", "个人网站"],
    ],
    [],
    [
      ["seo_title", "SEO 标题"],
      ["seo_description", "SEO 描述"],
    ],
    [
      ["icp_number", "ICP 备案号"],
      ["police_number", "公安备案号"],
      ["copyright", "版权声明"],
    ],
    [],
    [],
    [],
    [],
  ] as const;
  return (
    <>
      <nav
        aria-label={layout ? "全站布局" : "站点设置"}
        className={layout ? "bar" : "flex flex-wrap gap-2"}
      >
        {(layout ? [6, 4, 5] : [0, 1, 2, 3, 7, 8, 9, 10]).map((i) => {
          const label = [
            "基本信息",
            "站主资料",
            "外观",
            "SEO 优化",
            layoutTabs.footer,
            layoutTabs.social,
            layoutTabs.navigation,
            "GEO 优化",
            "访问统计",
            "邮件服务",
            "登录与注册",
          ][i];
          return (
            <Button
              variant={layout ? "ghost" : tab === i ? "default" : "outline"}
              key={label}
              aria-pressed={tab === i}
              onClick={async () => {
                if (tab === i) return;
                if (accessDirty && !(await ask("放弃未保存的配置？"))) return;
                setAccessDirty(false);
                mark(!!draft);
                set(i);
              }}
            >
              {label}
            </Button>
          );
        })}
      </nav>
      {tab >= 9 && (
        <AccessSettings
          key={tab}
          mail={tab === 9}
          mark={(v) => {
            setAccessDirty(v);
            mark(!!draft || v);
          }}
        />
      )}
      <div
        style={tab >= 9 ? { display: "none" } : undefined}
        className={
          layout
            ? "sheet-scroll settings-layout"
            : "settings-layout site-settings"
        }
      >
        <form
          id="site-settings"
          className={
            layout
              ? "fields"
              : "fields self-start rounded-2xl border bg-card p-5"
          }
          onInvalidCapture={(e) => {
            const node = e.target as HTMLInputElement;
            const page = groups.findIndex((group) =>
              group.some(([field]) => field === node.name),
            );
            if (node.closest("[data-settings-tab]"))
              set(
                Number(
                  node.closest<HTMLElement>("[data-settings-tab]")?.dataset
                    .settingsTab,
                ),
              );
            else if (node.closest(".footer-editor,.bottom-editor")) set(4);
            else if (node.closest(".social-editor")) set(5);
            else if (node.closest(".navigation-editor")) set(6);
            else if (page >= 0) set(page);
            requestAnimationFrame(() => node.focus());
          }}
          onSubmit={(e) => {
            e.preventDefault();
            run(async () => {
              await api("/admin/site", { method: "PUT", body: sitePayload(v) });
              update(null);
              mark(false);
            });
          }}
        >
          {groups.map(
            (fields, i) =>
              !!layout === (i >= 4 && i <= 6) && (
                <fieldset
                  key={i}
                  className={
                    i === 0
                      ? "w-full site-basics space-y-4 @min-[860px]:space-y-0"
                      : "w-full space-y-4"
                  }
                  disabled={busy}
                  hidden={tab !== i}
                >
                  {fields.map(([k, n]) => (
                    <label key={k}>
                      {n}
                      <input
                        type={
                          k === "founded_on"
                            ? "date"
                            : k === "website" || k === "github"
                              ? "url"
                              : "text"
                        }
                        max={
                          k === "founded_on"
                            ? new Date().toISOString().slice(0, 10)
                            : undefined
                        }
                        maxLength={
                          k === "copyright"
                            ? 240
                            : k === "icp_number" || k === "police_number"
                              ? 80
                              : undefined
                        }
                        placeholder={
                          k === "website" || k === "github"
                            ? "https://…"
                            : undefined
                        }
                        required={k === "title"}
                        pattern={
                          k === "website" || k === "github"
                            ? "https://.+"
                            : undefined
                        }
                        name={k}
                        value={v[k] ?? ""}
                        onChange={(e) => change({ [k]: e.target.value })}
                      />
                    </label>
                  ))}
                  {i === 0 && (
                    <>
                      <small>
                        建站日期留空时按最早公开文章计算，首日计 1 天（UTC）。
                      </small>
                      <label>
                        <SettingSwitch
                          name="closed"
                          checked={v.closed}
                          onCheckedChange={(on) => change({ closed: on })}
                        />{" "}
                        关闭全站评论
                      </label>
                      <label>
                        <SettingSwitch
                          checked={!v.registration_closed}
                          onCheckedChange={(on) =>
                            change({ registration_closed: !on })
                          }
                        />{" "}
                        允许用户注册
                      </label>
                      <Link className="action-link" href="/admin/categories">
                        配置首页推荐分类 ↗
                      </Link>
                    </>
                  )}
                  {i === 1 && (
                    <ImageField
                      set={(avatar) => change({ avatar })}
                      name="avatar"
                      title="站主头像"
                      value={v.avatar}
                    />
                  )}
                  {i === 2 && (
                    <>
                      <div>
                        <label htmlFor="site-brand">主题色</label>
                        <div className="brand-control">
                          <input
                            id="site-brand"
                            name="brand_color"
                            type="color"
                            value={v.brand_color}
                            onChange={(e) =>
                              change({ brand_color: e.target.value })
                            }
                          />
                          <code>{v.brand_color.toUpperCase()}</code>
                          <button
                            type="button"
                            className="action-link"
                            disabled={
                              v.brand_color.toLowerCase() === defaultBrand
                            }
                            onClick={() =>
                              change({ brand_color: defaultBrand })
                            }
                          >
                            <RotateCcw size={14} />
                            重置为默认色
                          </button>
                        </div>
                      </div>
                      <label>
                        显示模式
                        <select
                          name="theme"
                          value={v.theme}
                          onChange={(e) =>
                            change({ theme: e.target.value as Site["theme"] })
                          }
                        >
                          <option value="system">跟随系统</option>
                          <option value="light">浅色</option>
                          <option value="dark">深色</option>
                        </select>
                      </label>
                      <ImageField
                        set={(logo_asset_id) => change({ logo_asset_id })}
                        name="logo_asset_id"
                        value={v.logo_asset_id}
                        title="Logo"
                      />
                      <ImageField
                        set={(icon) => change({ icon })}
                        name="icon"
                        value={v.icon}
                        title="站点图标"
                      />
                    </>
                  )}
                  {[3, 7, 8].includes(i) && (
                    <DiscoveryFields
                      tab={i}
                      value={v.discovery ?? {}}
                      change={(discovery) => change({ discovery })}
                    />
                  )}
                  {i === 3 && (
                    <div>
                      <ImageField
                        set={(share_image_asset_id) =>
                          change({ share_image_asset_id })
                        }
                        name="share_image_asset_id"
                        value={v.share_image_asset_id}
                        title="分享图片"
                      />
                      <p className="mt-2 text-sm leading-6 text-muted-foreground">
                        分享网站链接时，支持链接预览的平台会读取这张默认配图。文章优先使用自己的封面，没有封面时使用这张图。
                      </p>
                    </div>
                  )}
                  {i === 4 && (
                    <>
                      <small>
                        填写完整备案号后，页脚会显示对应的查询链接。备案号留空可隐藏，版权声明留空时自动显示年份和站点名称。
                      </small>
                      <FooterEditor
                        pages={pages.data ?? []}
                        links={v.footer_links ?? []}
                        onChange={(footer_links) => change({ footer_links })}
                      />
                      <BottomEditor
                        site={v}
                        pages={pages.data ?? []}
                        change={change}
                      />
                    </>
                  )}
                  {i === 5 && (
                    <SocialEditor
                      site={v}
                      onChange={(social_links) => change({ social_links })}
                    />
                  )}
                  {i === 6 && (
                    <NavigationEditor
                      site={v}
                      pages={pages.data ?? []}
                      change={change}
                    />
                  )}
                </fieldset>
              ),
          )}
        </form>
        <SitePreview
          site={publishedSite(v, pages.data ?? [])}
          pages={pages.data ?? []}
          tab={tab}
        />
      </div>
      <footer style={tab >= 9 ? { display: "none" } : undefined}>
        {draft && site.version !== v.version ? (
          <p className="notice" role="alert">
            站点设置已在其他页面更新。请保留修改内容后重新打开设置。
          </p>
        ) : (
          notice
        )}
        {dismiss ? (
          <button disabled={busy} onClick={dismiss}>
            取消
          </button>
        ) : (
          <Button
            variant="outline"
            disabled={busy || !draft}
            onClick={async () => {
              if (await ask("确定放弃未保存的站点设置吗？")) {
                update(null);
                mark(false);
              }
            }}
          >
            放弃修改
          </Button>
        )}
        <button
          className="solid"
          form="site-settings"
          disabled={busy || v.version !== site.version}
        >
          {busy ? "保存中…" : "保存设置"}
        </button>
      </footer>
    </>
  );
}
function SitePreview({
  site,
  tab,
  pages,
}: {
  site: Site;
  tab: number;
  pages: PageSummary[];
}) {
  const title = site.seo_title || site.title;
  const brand = {
    background: site.brand_color,
    color: brandForeground(site.brand_color),
  };
  const terms = useData<import("@/lib/api/types").Term[]>(
    "/blog/terms",
    tab === 4 || tab === 5,
  );
  const articles = useData<Article[]>(
    "/blog/articles?limit=3",
    tab === 4 || tab === 5,
  );
  const friends = useData<Friend[]>("/blog/links", tab === 4 || tab === 5);
  if (tab === 4 || tab === 5)
    return (
      <section className="panel self-start site-preview">
        <h2>页脚预览</h2>
        <SiteFooter
          site={site}
          friends={friends.data}
          pages={pages}
          terms={terms.data}
          articles={articles.data}
          preview
        />
      </section>
    );
  if (tab === 6)
    return (
      <section className="panel self-start site-preview">
        <h2>顶部导航预览</h2>
        <SiteNavigation links={site.navigation ?? []} current="" preview />
      </section>
    );
  if (tab === 7 || tab === 8) return <DiscoveryPreview tab={tab} site={site} />;
  if (tab === 3)
    return (
      <section className="panel self-start site-preview">
        <SearchPreview
          title={title}
          description={site.seo_description || site.description}
          hidden={site.discovery?.no_index}
        />
        <h2>分享卡片预览</h2>
        <div className="share-card">
          {site.share_image_asset_id && (
            <Image
              unoptimized
              width={600}
              height={315}
              src={file(site.share_image_asset_id)}
              alt="分享图片预览"
            />
          )}
          <div className="grid gap-1 p-4">
            <strong>{title}</strong>
            <p className="text-muted-foreground line-clamp-3">
              {site.seo_description || site.description}
            </p>
          </div>
        </div>
        <small>以首页为例，实际排版和裁切由分享平台决定。</small>
      </section>
    );
  return (
    <section className="panel self-start site-preview">
      <h2>{tab === 2 ? "外观预览" : "展示预览"}</h2>
      {tab === 2 && (
        <div className="browser-preview">
          <div className="preview-tab">
            {site.icon ? (
              <Image
                src={file(site.icon)}
                width={16}
                height={16}
                unoptimized
                alt="浏览器标签页图标"
              />
            ) : (
              <Globe size={16} />
            )}
            <span className="truncate">{title}</span>
            <X size={13} className="ml-auto" />
          </div>
          <div className="wordmark">
            {site.logo_asset_id ? (
              <Image
                width={34}
                height={34}
                unoptimized
                src={file(site.logo_asset_id)}
                alt="页头 Logo"
              />
            ) : (
              <Layers style={brand} />
            )}
            {site.title}
          </div>
        </div>
      )}
      <div className="rounded-xl p-5" style={brand}>
        <h2>{site.slogan || site.title}</h2>
        <p>{site.subtitle || site.description}</p>
      </div>
      {tab === 2 ? (
        <small>上方依次预览浏览器标签页、博客页头和主题色。</small>
      ) : (
        <div>
          <b>{site.nickname || site.title}</b>
          <p>{site.bio}</p>
          <small>{site.announcement}</small>
        </div>
      )}
    </section>
  );
}
function ImageField({
  set,
  name,
  value: id,
  title,
}: {
  set: (value: string) => void;
  name: "avatar" | "logo_asset_id" | "icon" | "share_image_asset_id";
  value: string;
  title: string;
}) {
  const [open, toggle] = useState(false);
  return (
    <div className="asset-field">
      <input type="hidden" name={name} value={id} />
      <div className="asset-swatch">
        {id ? (
          <Image
            unoptimized
            alt={title}
            src={file(id)}
            width={48}
            height={48}
          />
        ) : name === "logo_asset_id" ? (
          <Layers />
        ) : name === "icon" ? (
          <Globe />
        ) : (
          <ImageIcon />
        )}
      </div>
      <div className="min-w-0">
        <b>{title}</b>
        {id ? (
          <div className="mt-1 flex flex-wrap items-center gap-x-3 text-xs">
            <a
              className="action-link"
              href={file(id)}
              target="_blank"
              rel="noreferrer"
            >
              查看原图
            </a>
            <button
              type="button"
              className="text-destructive"
              aria-label={"移除" + title}
              onClick={() => set("")}
            >
              移除
            </button>
          </div>
        ) : (
          <small className="block">
            {name === "logo_asset_id"
              ? "默认图标"
              : name === "icon"
                ? "浏览器默认"
                : "未设置"}
          </small>
        )}
      </div>
      <button
        type="button"
        className="asset-select"
        aria-label={(id ? "更换" : "选择") + title}
        onClick={() => toggle(true)}
      >
        {id ? "更换" : "选择"}图片
      </button>
      {open && (
        <AssetPicker
          publicImage
          title={"选择" + title}
          onClose={() => toggle(false)}
          onPick={(a) => {
            set(a.id);
            toggle(false);
          }}
        />
      )}
    </div>
  );
}
