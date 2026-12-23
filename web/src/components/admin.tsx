"use client";
import { useState, useEffect, type ReactNode } from "react";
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
  ["settings", "站点设置", SettingsIcon],
  ["account", "个人设置", UserRound],
] as const;
import { Overview } from "./overview";
import { Articles, Terms, Comments } from "./management";
import { useAction, useData } from "./desk-data";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import { Modal } from "./ui/modal";
import { Search, PanelLeft, Layers } from "lucide-react";
import Image from "next/image";
import { brandForeground } from "@/lib/brand";
function Commands() {
  const [open, set] = useState(false),
    [q, search] = useState("");
  const results = useData<{ rows: Article[] }>(
    "/admin/articles?page=1&limit=5&q=" + encodeURIComponent(q),
    open,
  );
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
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
                onClick={() => set(false)}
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
  const key = id === "new" ? "posts/new" : section;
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
  const sidebar = (
    <div className="sidebar">
      <Link href="/admin" className="desk-brand">
        <Layers />
        <span>
          博客管理<small>Knowledge Core</small>
        </span>
      </Link>
      <nav>
        {nav.map(([path, name, Icon], i) => (
          <div key={path}>
            {[0, 1, 7].includes(i) && (
              <p>{{ 0: "工作台", 1: "内容管理", 7: "系统设置" }[i]}</p>
            )}
            <Link
              title={name}
              aria-current={path === key ? "page" : undefined}
              href={"/admin" + (path ? "/" + path : "")}
              onClick={() => set(false)}
            >
              <Icon size={17} />
              <span>{name}</span>
            </Link>
          </div>
        ))}
      </nav>
      <Link href="/admin/account" className="identity">
        <i className="monogram">{username[0]}</i>
        <span>
          {username}
          <small>站点管理员</small>
        </span>
      </Link>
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
          <Commands />
          <Link href="/" target="_blank" title="查看博客">
            <ArrowUpRight size={18} />
          </Link>
          <ThemeToggle />
          <Link href="/admin/account" title={username}>
            <i className="monogram">{username[0]}</i>
          </Link>
          <button title="退出登录" onClick={logout}>
            <LogOut size={17} />
          </button>
        </header>
        <main className="workspace-content">
          {error && <p role="alert">{error}</p>}
          {section === "media" ? (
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
          ) : section === "settings" ? (
            <SettingsPage />
          ) : section === "account" ? (
            <Account />
          ) : (
            <Overview />
          )}
        </main>
      </div>
    </div>
  );
}
function Heading({ children }: { children: ReactNode }) {
  return <h1>{children}</h1>;
}
function SettingsPage() {
  const site = useData<Site>("/blog/site"),
    action = useAction();
  if (!site.data) return site.error ? message(site.error) : "加载中…";
  return <Settings action={action} key={site.data.version} site={site.data} />;
}
function Settings({
  site,
  action,
}: {
  site: Site;
  action: ReturnType<typeof useAction>;
}) {
  const [tab, set] = useState(0),
    [v, update] = useState(site),
    { busy, run, notice } = action;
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
    [["brand_color", "主题色"]],
    [
      ["seo_title", "SEO 标题"],
      ["seo_description", "SEO 描述"],
    ],
  ] as const;
  return (
    <>
      <Heading>站点设置</Heading>
      <div className="bar">
        {["基本信息", "站主资料", "外观", "搜索与分享"].map((label, i) => (
          <button
            key={label}
            className={tab === i ? "solid" : ""}
            onClick={() => set(i)}
          >
            {label}
          </button>
        ))}
      </div>
      <div className="overview">
        <form
          className="panel fields"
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
            run(() =>
              api("/admin/site", {
                method: "PUT",
                body: {
                  ...d,
                  closed: !!d.closed,
                  expected_version: site.version,
                },
              }),
            );
          }}
        >
          {groups.map((fields, i) => (
            <fieldset key={i} className="w-full space-y-4" hidden={tab !== i}>
              {fields.map(([k, n]) => (
                <label key={k}>
                  {n}
                  <input
                    type={
                      k === "brand_color"
                        ? "color"
                        : k === "website" || k === "github"
                          ? "url"
                          : "text"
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
                    value={v[k]}
                    onChange={(e) => update({ ...v, [k]: e.target.value })}
                  />
                </label>
              ))}
              {i === 0 && (
                <>
                  <label>
                    <input
                      type="checkbox"
                      name="closed"
                      defaultChecked={site.closed}
                    />{" "}
                    关闭全站评论
                  </label>
                  <Link className="underline" href="/admin/categories">
                    配置首页推荐分类 ↗
                  </Link>
                </>
              )}
              {i === 1 && (
                <ImageField
                  name="avatar"
                  title="站主头像"
                  value={site.avatar}
                />
              )}
              {i === 2 && (
                <>
                  <label>
                    显示模式
                    <select name="theme" defaultValue={site.theme}>
                      <option value="system">跟随系统</option>
                      <option value="light">浅色</option>
                      <option value="dark">深色</option>
                    </select>
                  </label>
                  <ImageField
                    name="logo_asset_id"
                    value={site.logo_asset_id}
                    title="Logo"
                  />
                  <ImageField name="icon" value={site.icon} title="站点图标" />
                </>
              )}
              {i === 3 && (
                <ImageField
                  name="share_image_asset_id"
                  value={site.share_image_asset_id}
                  title="分享图片"
                />
              )}
            </fieldset>
          ))}
          <button className="solid" disabled={busy}>
            保存设置
          </button>
          {notice}
        </form>
        <section className="panel self-start">
          <h2>展示预览</h2>
          <div
            className="my-4 rounded-xl p-6 text-white"
            style={{
              background: v.brand_color,
              color: brandForeground(v.brand_color),
            }}
          >
            <h2>{v.slogan || v.title}</h2>
            <p>{v.subtitle || v.description}</p>
          </div>
          <b>{v.nickname || v.title}</b>
          <p>{v.bio}</p>
          <small>{v.announcement}</small>
        </section>
      </div>
    </>
  );
}
function ImageField({
  name,
  value,
  title,
}: {
  name: string;
  value: string;
  title: string;
}) {
  const [id, set] = useState(value),
    [open, toggle] = useState(false);
  return (
    <div className="bar">
      <input type="hidden" name={name} value={id} />
      <button type="button" onClick={() => toggle(true)}>
        选择{title}
      </button>
      {id && (
        <>
          <Image
            unoptimized
            alt={title}
            src={"/api/v1/files/" + id + "/bytes"}
            width={45}
            height={45}
          />
          <a href={"/api/v1/files/" + id + "/bytes"} target="_blank">
            查看
          </a>
          <button type="button" onClick={() => set("")}>
            移除
          </button>
        </>
      )}
      {open && (
        <AssetPicker
          publicImage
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
function Account() {
  const user = useSession().data,
    sessions = useQuery({
      queryKey: ["sessions"],
      queryFn: () =>
        api<{ id: string; last_seen_at: number }[]>("/users/me/sessions"),
    }),
    { run, notice, busy } = useAction();
  if (!user) return null;
  return (
    <>
      <Heading>个人设置</Heading>
      {notice}
      <form
        className="panel fields"
        onSubmit={(e) => {
          e.preventDefault();
          const username = new FormData(e.currentTarget).get("username");
          run(() =>
            api("/users/me/username", {
              method: "POST",
              body: { username, expected_version: user.security_version },
            }),
          );
        }}
      >
        <label>
          用户名
          <input name="username" defaultValue={user.username} required />
        </label>
        <button className="solid" disabled={busy}>
          保存用户名
        </button>
      </form>
      <form
        className="panel fields"
        onSubmit={(e) => {
          e.preventDefault();
          const f = e.currentTarget;
          run(async () => {
            await api("/users/me/password", {
              method: "POST",
              body: Object.fromEntries(new FormData(f)),
            });
            f.reset();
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
