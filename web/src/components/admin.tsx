"use client";
import { Avatar } from "./profile-card";
import { ProfileHover, usePublicProfile } from "./profile-hover";
import { ReaderAdmin } from "./reader-admin";
import { AgentSettings } from "./agent-settings";
import { Users, Sparkles, Cable } from "lucide-react";
import { useState, useEffect, useRef } from "react";
import {
  LayoutGrid,
  FileText,
  PenLine,
  Folder,
  Tags,
  MessageSquare,
  Images,
  Settings as SettingsIcon,
  UserRound,
  ArrowUpRight,
  LogOut,
} from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { api, message } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import type { Article, Site } from "@/lib/api/types";
import { SafeLink as Link, useGuard } from "./providers";
import { ThemeToggle } from "./theme-toggle";
import { Files, AssetPicker } from "./real/files";
import { Writer } from "./writer";
const nav = [
  ["", "控制台", LayoutGrid],
  ["posts", "全部文章", FileText],
  ["posts/new", "写文章", PenLine],
  ["categories", "分类管理", Folder],
  ["tags", "标签管理", Tags],
  ["comments", "评论管理", MessageSquare],
  ["media", "媒体库", Images],
  ["users", "用户管理", Users],
  ["settings", "站点设置", SettingsIcon],
  ["ai", "AI 设置", Sparkles],
  ["mcp", "MCP 接入", Cable],
  ["account", "个人设置", UserRound],
] as const;
import { Overview } from "./overview";
import { Articles, Terms, Comments } from "./management";
import { ask, useAction, useData } from "./desk-data";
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
type Preferences = "settings" | "account" | "ai" | "mcp";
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
            .filter(([, name]) => name.includes(q))
            .map(([path, name, Icon]) => (
              <Link
                onClick={(event) => {
                  set(false);
                  if (
                    path === "ai" ||
                    path === "mcp" ||
                    path === "account" ||
                    path === "settings"
                  ) {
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
  const [folded, fold] = useState(Boolean(id)),
    [open, set] = useState(false),
    [error, fail] = useState(""),
    session = useSession(),
    guard = useGuard();
  const direct =
    section === "ai" ||
    section === "mcp" ||
    section === "settings" ||
    section === "account";
  const [drawer, display] = useState<Preferences | null>(
    direct ? section : null,
  );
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
  const key = direct ? "" : id === "new" ? "posts/new" : section;
  const title =
    id && id !== "new" ? "编辑文章" : nav.find((n) => n[0] === key)?.[1];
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
        {nav.map(([path, name, Icon], i) => (
          <div key={path}>
            {[0, 1, 8].includes(i) && (
              <p>{{ 0: "工作台", 1: "内容管理", 8: "系统设置" }[i]}</p>
            )}
            <Link
              title={name}
              aria-current={path === key ? "page" : undefined}
              href={"/admin" + (path ? "/" + path : "")}
              onClick={(event) => {
                set(false);
                if (
                  path === "ai" ||
                  path === "mcp" ||
                  path === "account" ||
                  path === "settings"
                ) {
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
      <ProfileHover username={session.data?.username}>
        <Link
          href="/admin/account"
          onClick={(e) => {
            e.preventDefault();
            show("account");
          }}
          className="identity"
        >
          {portrait}
          <span>
            {username}
            <small>站点管理员</small>
          </span>
        </Link>
      </ProfileHover>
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
          <ProfileHover username={session.data?.username}>
            <Link
              href="/admin/account"
              onClick={(e) => {
                e.preventDefault();
                show("account");
              }}
              aria-label={"个人设置 · " + username}
              className="account-portrait"
            >
              {portrait}
            </Link>
          </ProfileHover>
          <button title="退出登录" onClick={logout}>
            <LogOut size={17} />
          </button>
        </header>
        <main className="workspace-content">
          {error && <p role="alert">{error}</p>}
          {section === "users" ? (
            <ReaderAdmin />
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
function PreferencesDrawer({
  page,
  close,
  restore,
}: {
  page: Preferences;
  close: () => void;
  restore: () => void;
}) {
  const agent = page === "ai" || page === "mcp";
  const site = page === "settings";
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
          agent
            ? "preferences agent-settings"
            : site
              ? "preferences site-settings"
              : "preferences account-settings"
        }
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          restore();
        }}
      >
        <header>
          <SheetTitle>{nav.find((n) => n[0] === page)?.[1]}</SheetTitle>
          <SheetDescription>
            {agent
              ? page === "ai"
                ? "连接模型服务，控制生成与问答用量"
                : "为外部助手分配管理权限"
              : site
                ? "管理博客信息、外观与分享内容"
                : "管理登录信息与活跃会话"}
          </SheetDescription>
        </header>
        {agent ? (
          <AgentSettings page={page} mark={mark} />
        ) : site ? (
          <SettingsPage mark={mark} dismiss={dismiss} />
        ) : (
          <div className="sheet-scroll">
            <Account mark={mark} />
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
const defaultBrand = "#425aef";
type SettingsControls = { mark: MarkChanged; dismiss: () => void };
function SettingsPage(props: SettingsControls) {
  const site = useData<Site>("/blog/site");
  if (!site.data) return site.error ? message(site.error) : "加载中…";
  return <Settings {...props} site={site.data} />;
}
function Settings({ site, mark, dismiss }: SettingsControls & { site: Site }) {
  const [tab, set] = useState(0);
  const [draft, update] = useState<{ base: Site; value: Site } | null>(null);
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
  ] as const;
  return (
    <>
      <div className="bar">
        {["基本信息", "站主资料", "外观", "搜索与分享"].map((label, i) => (
          <button key={label} aria-pressed={tab === i} onClick={() => set(i)}>
            {label}
          </button>
        ))}
      </div>
      <div className="sheet-scroll settings-layout">
        <form
          id="site-settings"
          className="fields"
          onInvalidCapture={(e) => {
            const node = e.target as HTMLInputElement;
            const page = groups.findIndex((group) =>
              group.some(([field]) => field === node.name),
            );
            if (page >= 0) set(page);
            requestAnimationFrame(() => node.focus());
          }}
          onSubmit={(e) => {
            e.preventDefault();
            const d = Object.fromEntries(new FormData(e.currentTarget));
            run(async () => {
              await api("/admin/site", {
                method: "PUT",
                body: {
                  ...d,
                  closed: !!d.closed,
                  expected_version: v.version,
                },
              });
              update(null);
              mark(false);
            });
          }}
        >
          {groups.map((fields, i) => (
            <fieldset
              key={i}
              className="w-full space-y-4"
              disabled={busy}
              hidden={tab !== i}
            >
              {fields.map(([k, n]) => (
                <label key={k}>
                  {n}
                  <input
                    type={k === "website" || k === "github" ? "url" : "text"}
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
                    value={v[k]}
                    onChange={(e) => change({ [k]: e.target.value })}
                  />
                </label>
              ))}
              {i === 0 && (
                <>
                  <label>
                    <input
                      type="checkbox"
                      name="closed"
                      checked={v.closed}
                      onChange={(e) => change({ closed: e.target.checked })}
                    />{" "}
                    关闭全站评论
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
                        disabled={v.brand_color.toLowerCase() === defaultBrand}
                        onClick={() => change({ brand_color: defaultBrand })}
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
            </fieldset>
          ))}
        </form>
        <SitePreview site={v} tab={tab} />
      </div>
      <footer>
        {draft && site.version !== v.version ? (
          <p className="notice" role="alert">
            站点设置已在其他页面更新。请保留修改内容后重新打开设置。
          </p>
        ) : (
          notice
        )}
        <button disabled={busy} onClick={dismiss}>
          取消
        </button>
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
function SitePreview({ site, tab }: { site: Site; tab: number }) {
  const title = site.seo_title || site.title;
  const brand = {
    background: site.brand_color,
    color: brandForeground(site.brand_color),
  };
  if (tab === 3)
    return (
      <section className="panel self-start site-preview">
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
function Account({ mark }: { mark: MarkChanged }) {
  const user = useSession().data,
    sessions = useQuery({
      queryKey: ["sessions"],
      queryFn: () =>
        api<{ id: string; last_seen_at: number }[]>("/users/me/sessions"),
    }),
    { run, notice, busy } = useAction();
  const [name, rename] = useState<string>();
  const [password, editingPassword] = useState(false);
  useEffect(() => {
    mark(password || (name !== undefined && name !== user?.username));
  }, [password, name, user?.username, mark]);
  if (!user) return null;
  return (
    <>
      {notice}
      <form
        className="panel fields"
        onSubmit={(e) => {
          e.preventDefault();
          const username = new FormData(e.currentTarget).get("username");
          run(async () => {
            await api("/users/me/username", {
              method: "POST",
              body: { username, expected_version: user.security_version },
            });
            rename(undefined);
          });
        }}
      >
        <label>
          用户名
          <input
            name="username"
            defaultValue={user.username}
            onChange={(e) => rename(e.target.value)}
            required
          />
        </label>
        <button className="solid" disabled={busy}>
          保存用户名
        </button>
      </form>
      <form
        className="panel fields"
        onChange={(e) =>
          editingPassword(
            Array.from(new FormData(e.currentTarget).values()).some(Boolean),
          )
        }
        onSubmit={(e) => {
          e.preventDefault();
          const f = e.currentTarget;
          run(async () => {
            await api("/users/me/password", {
              method: "POST",
              body: Object.fromEntries(new FormData(f)),
            });
            f.reset();
            editingPassword(false);
          });
        }}
      >
        <label>
          当前密码
          <input name="current_password" type="password" required />
        </label>
        <label>
          新密码
          <input name="new_password" type="password" required />
        </label>
        <button className="solid" disabled={busy}>
          修改密码
        </button>
      </form>
      <section className="panel">
        <h2>登录会话</h2>
        {sessions.data?.map((v) => (
          <div key={v.id} className="line">
            最近活跃 {new Date(v.last_seen_at * 1000).toLocaleString()}
            <button
              onClick={() =>
                run(() =>
                  api("/users/me/sessions/" + v.id, { method: "DELETE" }),
                )
              }
            >
              结束会话
            </button>
          </div>
        ))}
      </section>
    </>
  );
}
