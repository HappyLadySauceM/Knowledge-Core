import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, RotateCcw } from "lucide-react";
import { api } from "@/lib/api/client";
import type { SidebarItem, Site, Article, Term } from "@/lib/api/types";
import { cards, locations, icons, newCard, defaults } from "@/lib/sidebar";
import { controls } from "./footer-editor";
import { ImageField } from "./image-field";
import { SettingSwitch } from "./ui/setting-switch";
import { Button } from "./ui/button";
import { Rail } from "./blog-home";
import { ask, useData } from "./desk-data";

function options(values: Record<string, string>) {
  return Object.entries(values).map(([k, v]) => (
    <option key={k} value={k}>
      {v}
    </option>
  ));
}
export function SidebarEditor({
  site,
  change,
}: {
  site: Site;
  change: (items: SidebarItem[]) => void;
}) {
  const rows = site.sidebar ?? defaults;
  const [open, setOpen] = useState("");
  const terms = useData<Term[]>("/blog/terms");
  return (
    <div className="grid min-w-0 gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <b>侧栏组件 · {rows.length}/24</b>
        <Button
          type="button"
          variant="ghost"
          onClick={async () => {
            if (await ask("恢复默认的五个组件？保存设置后生效。")) {
              setOpen("");
              change(defaults);
            }
          }}
        >
          <RotateCcw />
          恢复默认
        </Button>
      </div>
      <small>拖动手柄或使用箭头排序。关闭开关可保留配置并隐藏组件。</small>
      {rows.map((w, i) => {
        const { buttons, drop } = controls(rows, i, change, "sidebar");
        const expanded = w.id === open;
        return (
          <div
            key={w.id}
            {...drop}
            className="min-w-0 rounded-xl border bg-card p-3"
          >
            <div className="flex flex-wrap items-center gap-2">
              <button
                className="flex min-w-24 flex-1 items-center gap-1 text-left text-sm font-medium"
                type="button"
                aria-expanded={expanded}
                onClick={() => setOpen(expanded ? "" : w.id)}
              >
                <ChevronDown
                  size={16}
                  className={expanded ? "rotate-180" : ""}
                />
                <span className="truncate">{w.title || cards[w.type]}</span>
              </button>
              <SettingSwitch
                aria-label={"显示" + cards[w.type]}
                checked={!w.disabled}
                onCheckedChange={(v) =>
                  change(
                    rows.map((x) => (x === w ? { ...w, disabled: !v } : x)),
                  )
                }
              />
              {buttons}
            </div>
            {expanded && (
              <Fields
                w={w}
                terms={terms.data ?? []}
                patch={(values) =>
                  change(rows.map((x) => (x === w ? { ...w, ...values } : x)))
                }
              />
            )}
          </div>
        );
      })}
      <label>
        添加组件
        <select
          value=""
          disabled={rows.length >= 24}
          onChange={(e) => {
            const item = newCard(
              e.target.value as SidebarItem["type"],
              crypto.randomUUID(),
            );
            change([...rows, item]);
            setOpen(item.id);
          }}
        >
          <option disabled value="">
            选择组件类型…
          </option>
          {options(cards)}
        </select>
      </label>
    </div>
  );
}
function Fields({
  w,
  terms,
  patch,
}: {
  w: SidebarItem;
  terms: Term[];
  patch: (p: Partial<SidebarItem>) => void;
}) {
  const field = (
    key: keyof SidebarItem,
    label: string,
    maxLength = 60,
    placeholder = "",
  ) => (
    <label>
      {label}
      <input
        maxLength={maxLength}
        value={String(w[key] ?? "")}
        placeholder={placeholder}
        onChange={(e) => patch({ [key]: e.target.value })}
      />
    </label>
  );
  const select = (
    key: keyof SidebarItem,
    label: string,
    values: Record<string, string>,
  ) => (
    <label>
      {label}
      <select
        value={String(w[key] ?? "")}
        onChange={(e) => patch({ [key]: e.target.value })}
      >
        {options(values)}
      </select>
    </label>
  );
  const toggle = (label: string, on: boolean, set: (v: boolean) => void) => (
    <div className="flex items-center gap-2 text-sm">
      <SettingSwitch aria-label={label} checked={on} onCheckedChange={set} />
      {label}
    </div>
  );
  const switches = (
    values: Record<string, string>,
    key: "hide" | "exclude" = "hide",
  ) => (
    <div className="flex flex-wrap gap-x-4">
      {Object.entries(values).map(([k, label]) => {
        const list = w[key] ?? [];
        return (
          <div key={k}>
            {toggle(label, !list.includes(k), (v) =>
              patch({ [key]: v ? list.filter((x) => x !== k) : [...list, k] }),
            )}
          </div>
        );
      })}
    </div>
  );
  const image = (title: string, key: "avatar" | "image" = "image") => (
    <ImageField
      title={title}
      name="sidebar"
      value={w[key] ?? ""}
      set={(v) => patch({ [key]: v })}
    />
  );
  const links = w.links ?? [];
  return (
    <div className="mt-3 grid min-w-0 gap-3 border-t pt-3">
      {w.title && w.title !== cards[w.type] && <b>{cards[w.type]}</b>}
      {field("title", "组件标题", 60, "留空隐藏标题")}
      {select("icon", "标题图标", { "": "默认", ...icons })}
      {w.type === "profile" && (
        <>
          {toggle("使用站主资料", !w.custom, (v) => patch({ custom: !v }))}
          {w.custom && (
            <>
              {image("名片头像", "avatar")}
              {field("nickname", "昵称", 240)}
              {field("bio", "简介", 240)}
              {field("github", "GitHub", 500, "https://…")}
              {field("website", "个人网站", 500, "https://…")}
            </>
          )}
          {select("background", "背景样式", {
            "": "默认",
            solid: "纯色",
            gradient: "渐变色",
            image: "图片",
          })}
          {w.background === "image" && image("背景图")}
          {(w.background === "solid" || w.background === "gradient") && (
            <label>
              背景色
              <input
                type="color"
                value={w.color || "#548cff"}
                onChange={(e) => patch({ color: e.target.value })}
              />
            </label>
          )}
          {w.background === "gradient" && (
            <label>
              结束色
              <input
                type="color"
                value={w.end_color || "#4158e8"}
                onChange={(e) => patch({ end_color: e.target.value })}
              />
            </label>
          )}
          {switches({
            avatar: "头像",
            name: "昵称",
            bio: "简介",
            archives: "文章数",
            categories: "分类数",
            tags: "标签数",
            github: "GitHub",
            website: "个人网站",
            button: "底部按钮",
          })}
          {!w.hide?.includes("button") && (
            <>
              {field("button", "按钮文字", 60, "订阅 RSS")}
              {field("url", "按钮地址", 1000, "/rss.xml")}
            </>
          )}
        </>
      )}
      {["recent", "archives", "tags"].includes(w.type) && (
        <label>
          展示数量（0 表示全部）
          <input
            type="number"
            min={0}
            max={100}
            value={w.limit || ""}
            placeholder="全部"
            onChange={(e) => patch({ limit: Number(e.target.value) })}
          />
        </label>
      )}
      {w.type === "tags" && (
        <>
          {select("sort", "排序", {
            "": "默认顺序",
            count: "文章数从多到少",
            name: "名称",
          })}
          {switches({ color: "彩色标签" })}
          <label>
            指定标签（留空显示全部）
            <select
              multiple
              value={w.tags ?? []}
              onChange={(e) =>
                patch({
                  tags: Array.from(e.target.selectedOptions, (o) => o.value),
                })
              }
            >
              {terms
                .filter((t) => t.kind === "tags")
                .map((t) => (
                  <option key={t.slug} value={t.slug}>
                    {t.name}
                  </option>
                ))}
            </select>
          </label>
          <Button
            type="button"
            variant="outline"
            onClick={() => patch({ tags: [] })}
          >
            清除筛选
          </Button>
        </>
      )}
      {w.type === "recent" && (
        <>
          <label>
            指定分类
            <select
              value={w.category ?? ""}
              onChange={(e) => patch({ category: e.target.value })}
            >
              <option value="">全部分类</option>
              {terms
                .filter((t) => t.kind === "categories")
                .map((t) => (
                  <option key={t.slug} value={t.slug}>
                    {t.name}
                  </option>
                ))}
            </select>
          </label>
          {switches({ cover: "展示封面" })}
          {toggle("展示日期", !!w.show_date, (show_date) =>
            patch({ show_date }),
          )}
        </>
      )}
      {w.type === "archives" && (
        <>
          {toggle("按年归档", !!w.yearly, (yearly) => patch({ yearly }))}
          {switches({ count: "展示篇数" })}
        </>
      )}
      {w.type === "stats" &&
        switches({ posts: "文章总数", days: "建站天数", words: "全站字数" })}
      {w.type === "markdown" && (
        <label>
          Markdown 内容
          <textarea
            rows={8}
            maxLength={10000}
            value={w.markdown ?? ""}
            placeholder="支持 Markdown 排版，不执行 HTML。"
            onChange={(e) => patch({ markdown: e.target.value })}
          />
        </label>
      )}
      {w.type === "image" && (
        <>
          {image("卡片图片")}
          {field("alt", "图片说明", 240)}
          {field("url", "跳转地址", 1000, "可选，站内路径或 HTTPS 地址")}
        </>
      )}
      {w.type === "links" && (
        <>
          {links.map((l, i) => {
            const { buttons, drop } = controls(
              links,
              i,
              (links) => patch({ links }),
              "sidebar-links",
            );
            return (
              <div
                key={i}
                {...drop}
                className="grid gap-2 rounded-lg border p-3"
              >
                {buttons}
                {(["label", "url"] as const).map((k) => (
                  <label key={k}>
                    {k === "label" ? "链接名称" : "站内路径或 HTTPS 地址"}
                    <input
                      required
                      maxLength={k === "label" ? 60 : 1000}
                      value={l[k]}
                      onChange={(e) =>
                        patch({
                          links: links.map((a, j) =>
                            j === i ? { ...a, [k]: e.target.value } : a,
                          ),
                        })
                      }
                    />
                  </label>
                ))}
              </div>
            );
          })}
          <Button
            type="button"
            variant="outline"
            disabled={links.length >= 24}
            onClick={() => patch({ links: [...links, { label: "", url: "" }] })}
          >
            添加链接
          </Button>
        </>
      )}
      <b className="border-t pt-3">展示位置</b>
      {switches(locations, "exclude")}
      <label>
        展示设备
        <select
          value={w.mobile_only ? "mobile" : w.desktop_only ? "desktop" : ""}
          onChange={(e) =>
            patch({
              mobile_only: e.target.value === "mobile",
              desktop_only: e.target.value === "desktop",
            })
          }
        >
          {options({ "": "全部设备", desktop: "仅桌面端", mobile: "仅移动端" })}
        </select>
      </label>
    </div>
  );
}
export function SidebarPreview({ site }: { site: Site }) {
  const [page, setPage] = useState("home");
  const [mobile, setMobile] = useState(false);
  const terms = useData<Term[]>("/blog/terms");
  const posts = useQuery({
    queryKey: ["/blog/articles?directory=1"],
    queryFn: async ({ signal }) => {
      const all: Article[] = [];
      for (;;) {
        const batch = await api<Article[]>(
          "/blog/articles?directory=1&offset=" + all.length,
          { signal },
        );
        all.push(...batch);
        if (batch.length < 1000) return all;
      }
    },
  });
  return (
    <section className="site-preview panel self-start sidebar-panel">
      <h2>侧栏预览</h2>
      <div className="flex gap-2">
        <select
          aria-label="预览页面"
          value={page}
          onChange={(e) => setPage(e.target.value)}
        >
          {options(locations)}
        </select>
        <select
          aria-label="预览设备"
          value={mobile ? "mobile" : "desktop"}
          onChange={(e) => setMobile(e.target.value === "mobile")}
        >
          {options({ desktop: "桌面端", mobile: "移动端" })}
        </select>
      </div>
      {terms.error || posts.error ? (
        <p>预览数据加载失败</p>
      ) : !terms.data || !posts.data ? (
        <p>加载中…</p>
      ) : (
        <div
          inert
          className="journal sidebar-preview"
          style={{ width: mobile ? 350 : 296 }}
        >
          <Rail
            site={site}
            names={terms.data}
            all={posts.data}
            preview={{ page, mobile }}
          />
        </div>
      )}
    </section>
  );
}
