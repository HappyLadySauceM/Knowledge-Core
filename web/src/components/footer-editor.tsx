import { useState } from "react";
import {
  builtins,
  defaultNav,
  defaultBottom,
  navigationGroups,
  linksPageID,
} from "@/lib/pages";
import type { PageSummary, SiteLink } from "@/lib/api/types";
import { ArrowDown, ArrowUp, GripVertical, Trash2 } from "lucide-react";
import type { Site, Social } from "@/lib/api/types";
import { platforms, socialLinks } from "./social";
import { Button } from "./ui/button";

function move<T>(rows: T[], from: number, to: number) {
  const copy = rows.slice();
  copy.splice(to, 0, ...copy.splice(from, 1));
  return copy;
}
function controls<T>(
  rows: T[],
  i: number,
  set: (rows: T[]) => void,
  kind: string,
) {
  const mime = "application/x-" + kind;
  return {
    drop: {
      onDragOver: (e: React.DragEvent) => {
        if (e.dataTransfer.types.includes(mime)) e.preventDefault();
      },
      onDrop: (e: React.DragEvent) => {
        if (!e.dataTransfer.types.includes(mime)) return;
        e.preventDefault();
        e.stopPropagation();
        const from = Number(e.dataTransfer.getData(mime));
        if (
          Number.isInteger(from) &&
          from >= 0 &&
          from < rows.length &&
          from !== i
        )
          set(move(rows, from, i));
      },
    },
    buttons: (
      <div className="flex items-center gap-1">
        <span
          draggable
          title="拖动排序"
          className="cursor-grab p-1"
          onDragStart={(e) => e.dataTransfer.setData(mime, String(i))}
        >
          <GripVertical size={16} />
        </span>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="上移"
          disabled={!i}
          onClick={() => set(move(rows, i, i - 1))}
        >
          <ArrowUp />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="下移"
          disabled={i === rows.length - 1}
          onClick={() => set(move(rows, i, i + 1))}
        >
          <ArrowDown />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="移除"
          className="text-destructive"
          onClick={() => set(rows.filter((_, j) => i !== j))}
        >
          <Trash2 />
        </Button>
      </div>
    ),
  };
}
export function SocialEditor({
  site,
  onChange,
}: {
  site: Site;
  onChange: (value: Social[]) => void;
}) {
  const rows = socialLinks(site);
  return (
    <div className="social-editor grid w-full gap-3">
      <div className="flex items-center justify-between">
        <strong>社交媒体</strong>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={rows.length >= 24}
          onClick={() =>
            onChange([
              ...rows,
              { platform: "custom", url: "", label: "", enabled: true },
            ])
          }
        >
          添加社交媒体
        </Button>
      </div>
      <small>
        拖动手柄或使用箭头调整图标顺序。中间展示站主头像，未设置时使用 Logo
        或首字。
      </small>
      {rows.map((item, i) => {
        const { drop, buttons } = controls(rows, i, onChange, "social");
        const update = (value: Partial<Social>) =>
          onChange(rows.map((v, j) => (j === i ? { ...v, ...value } : v)));
        const [name, Icon] = platforms[item.platform];
        return (
          <div
            key={i}
            {...drop}
            className="grid gap-2 rounded-xl border bg-muted/30 p-3"
          >
            <div className="flex flex-wrap items-center justify-between">
              <label style={{ width: "auto", margin: 0 }}>
                <input
                  type="checkbox"
                  checked={item.enabled}
                  onChange={(e) => update({ enabled: e.target.checked })}
                />{" "}
                显示
              </label>
              {buttons}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <label>
                <Icon className="mr-1 inline" />
                平台
                <select
                  value={item.platform}
                  onChange={(e) => {
                    const platform = e.target.value as Social["platform"];
                    update({
                      platform,
                      label:
                        !item.label || item.label === name
                          ? platforms[platform][0]
                          : item.label,
                      url:
                        platform === "rss"
                          ? "/rss.xml"
                          : item.url === "/rss.xml" ||
                              item.platform === "email" ||
                              platform === "email"
                            ? ""
                            : item.url,
                    });
                  }}
                >
                  {Object.entries(platforms).map(([key, [label]]) => (
                    <option key={key} value={key}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                显示名称
                <input
                  required
                  maxLength={60}
                  value={item.label}
                  onChange={(e) => update({ label: e.target.value })}
                />
              </label>
            </div>
            <label>
              {item.platform === "email" ? "邮箱地址" : "目标地址"}
              <input
                required
                maxLength={item.platform === "email" ? 254 : 1000}
                type={item.platform === "email" ? "email" : "text"}
                pattern={
                  item.platform === "email"
                    ? undefined
                    : "(?:https://.+|/(?!/).*)"
                }
                placeholder={
                  item.platform === "email"
                    ? "hello@example.com"
                    : "HTTPS 链接或 / 开头的路径"
                }
                value={item.url}
                onChange={(e) => update({ url: e.target.value })}
              />
            </label>
          </div>
        );
      })}
    </div>
  );
}

type Links = Site["footer_links"];
export function FooterEditor({
  pages,
  links,
  onChange,
}: {
  pages: PageSummary[];
  links: Links;
  onChange: (links: Links) => void;
}) {
  const groups = Array.from(new Set(links.map((v) => v.group)), (key) =>
    links.filter((v) => v.group === key),
  );
  const save = (next: Links[]) => onChange(next.flat());
  const add = (group: string) =>
    onChange([...links, { group, label: "", url: "" }]);
  const full = links.length >= 41;
  return (
    <div className="footer-editor grid w-full gap-3 border-t pt-5">
      <div className="flex items-center justify-between">
        <strong>页脚链接</strong>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={full}
          onClick={() => add(links.at(-1)?.group ?? "")}
        >
          添加链接
        </Button>
      </div>
      <small>
        同名分组合并为一列。拖动手柄或使用箭头排序。选择内容预览可展示对应页面的摘要或列表。
      </small>
      <div className="flex flex-wrap gap-1">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={full}
          onClick={() => {
            let n = groups.length + 1;
            while (links.some((v) => v.group === "分组 " + n)) n++;
            add("分组 " + n);
          }}
        >
          新增分组
        </Button>
      </div>
      {groups.map((rows, i) => {
        const { buttons, drop } = controls(groups, i, save, "groups");
        const replace = (list: Links) =>
          save(groups.map((g, k) => (k === i ? list : g)));
        return (
          <div
            key={i}
            {...drop}
            className="grid min-w-0 gap-3 rounded-xl border bg-muted/30 p-3"
          >
            <div className="flex flex-wrap items-center justify-between">
              <strong>第 {i + 1} 列</strong>
              {buttons}
            </div>
            <label>
              分组
              <input
                maxLength={30}
                placeholder="分组名称（可选）"
                value={rows[0].group}
                onChange={(e) =>
                  replace(rows.map((v) => ({ ...v, group: e.target.value })))
                }
              />
            </label>
            {rows.map((v, j) => {
              const order = controls(rows, j, replace, "links-" + i);
              return (
                <div key={j} {...order.drop} className="border-t pt-2">
                  <div className="flex flex-wrap items-center justify-between">
                    <small>链接 {j + 1}</small>
                    {order.buttons}
                  </div>
                  <LinkFields
                    pages={pages}
                    link={v}
                    change={(next) =>
                      replace(rows.map((link, k) => (j === k ? next : link)))
                    }
                  />
                </div>
              );
            })}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={full}
              onClick={() => add(rows[0].group)}
            >
              在本组添加
            </Button>
          </div>
        );
      })}
    </div>
  );
}

const iconNames = {
  home: "首页",
  file: "文章",
  folder: "分类",
  tags: "标签",
  archive: "归档",
  info: "信息",
  link: "链接",
  search: "搜索",
  user: "人物",
  star: "星标",
  book: "书籍",
  rss: "订阅",
};
function LinkFields({
  link,
  pages,
  change,
  nav = false,
  bottom = false,
}: {
  link: SiteLink;
  pages: PageSummary[];
  change: (v: SiteLink) => void;
  nav?: boolean;
  bottom?: boolean;
}) {
  const [query, search] = useState("");
  const matches = (s: string) =>
    s.toLowerCase().includes(query.trim().toLowerCase());
  const options = pages.filter(
    (p) =>
      p.id !== linksPageID &&
      (p.id === link.page_id || matches(p.title + " " + p.slug)),
  );
  const [custom, manual] = useState(false);
  const builtin = custom
    ? undefined
    : builtins.find(([, url]) => url === link.url);
  const id = link.page_id || builtin?.[1] || "";
  return (
    <>
      {pages.length > 8 && (
        <input
          type="search"
          aria-label="筛选目标页面"
          placeholder="搜索页面标题或路径"
          value={query}
          onChange={(e) => search(e.target.value)}
        />
      )}
      <label>
        目标页面
        <select
          value={id}
          onChange={(e) => {
            const key = e.target.value;
            search("");
            manual(!key);
            const target = builtins.find(([, url]) => url === key);
            const page = options.find((p) => p.id === key);
            const old = builtin?.[0] || options.find((p) => p.id === id)?.title;
            change({
              ...link,
              url: target?.[1] || "",
              page_id: page?.id,
              label:
                link.label && link.label !== old
                  ? link.label
                  : target?.[0] || page?.title || "",
              preview: key ? link.preview : false,
            });
          }}
        >
          <option value="">自定义地址</option>
          <optgroup label="内置页面">
            {builtins
              .filter(([n, url]) => url === id || matches(n + " " + url))
              .map(([n, url]) => (
                <option key={url} value={url}>
                  {n} · {url}
                </option>
              ))}
          </optgroup>
          <optgroup label="自定义页面">
            {link.page_id && !options.some((p) => p.id === id) && (
              <option value={id}>已撤回或暂不可用</option>
            )}
            {options.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title} · /pages/{p.slug}
              </option>
            ))}
          </optgroup>
        </select>
      </label>
      {!id && (
        <label>
          链接地址
          <input
            required
            maxLength={1000}
            pattern="(?:https://.+|/(?!/).*)"
            placeholder="站内路径或 HTTPS 地址"
            value={link.url}
            onChange={(e) => {
              manual(true);
              change({ ...link, url: e.target.value });
            }}
          />
        </label>
      )}
      {nav ? (
        <label>
          图标
          <select
            value={link.icon || ""}
            onChange={(e) => change({ ...link, icon: e.target.value })}
          >
            <option value="">自动</option>
            {Object.entries(iconNames).map(([k, n]) => (
              <option key={k} value={k}>
                {n}
              </option>
            ))}
          </select>
        </label>
      ) : (
        !bottom &&
        id && (
          <label>
            展示方式
            <select
              value={link.preview ? "preview" : "link"}
              onChange={(e) =>
                change({ ...link, preview: e.target.value === "preview" })
              }
            >
              <option value="link">普通链接</option>
              <option value="preview">内容预览</option>
            </select>
          </label>
        )
      )}
      <label>
        链接名称
        <input
          required
          maxLength={60}
          value={link.label}
          onChange={(e) => change({ ...link, label: e.target.value })}
        />
      </label>
      <label>
        <input
          type="checkbox"
          checked={!link.hidden}
          onChange={(e) => change({ ...link, hidden: !e.target.checked })}
        />{" "}
        显示链接
      </label>
    </>
  );
}
export function NavigationEditor({
  site,
  pages,
  change,
}: {
  site: Site;
  pages: PageSummary[];
  change: (v: Partial<Site>) => void;
}) {
  const groups = navigationGroups(site.navigation ?? defaultNav);
  const save = (items: Links[]) => change({ navigation: items.flat() });
  const full = groups.flat().length >= 24;
  function add(menu: boolean) {
    let n = groups.length + 1;
    while (groups.some((g) => g[0].group === "栏目 " + n)) n++;
    save([...groups, [{ group: menu ? "栏目 " + n : "", label: "", url: "" }]]);
  }
  return (
    <div className="navigation-editor grid w-full gap-3">
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={full}
          onClick={() => add(false)}
        >
          新增导航
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={full}
          onClick={() => add(true)}
        >
          新增下拉菜单
        </Button>
      </div>
      <small>拖动调整栏目和子菜单顺序。同名栏目合并为一个下拉菜单。</small>
      {groups.map((rows, i) => {
        const menu = !!rows[0].group;
        const order = controls(groups, i, save, "nav-groups");
        const replace = (list: Links) =>
          save(groups.map((g, k) => (i === k ? list : g)));
        return (
          <div
            key={i}
            {...order.drop}
            className="grid gap-3 rounded-xl border bg-muted/30 p-3"
          >
            <div className="flex items-center justify-between">
              <strong>
                {menu ? "下拉菜单" : "导航链接"} {i + 1}
              </strong>
              {order.buttons}
            </div>
            {menu && (
              <>
                <label>
                  栏目名称
                  <input
                    required
                    maxLength={30}
                    pattern=".*\S.*"
                    value={rows[0].group === " " ? "" : rows[0].group}
                    onChange={(e) =>
                      replace(
                        rows.map((l) => ({
                          ...l,
                          group: e.target.value || " ",
                        })),
                      )
                    }
                  />
                </label>
                <label>
                  <input
                    type="checkbox"
                    checked={rows.some((l) => !l.hidden)}
                    onChange={(e) =>
                      replace(
                        rows.map((l) => ({ ...l, hidden: !e.target.checked })),
                      )
                    }
                  />{" "}
                  显示栏目
                </label>
              </>
            )}
            {rows.map((link, j) => {
              const sub = controls(rows, j, replace, "nav-" + i);
              return (
                <div key={j} {...sub.drop} className="grid gap-2">
                  {menu && (
                    <div className="flex items-center justify-between border-t pt-2">
                      子菜单 {j + 1}
                      {sub.buttons}
                    </div>
                  )}
                  <LinkFields
                    nav
                    pages={pages}
                    link={link}
                    change={(next) =>
                      replace(rows.map((l, k) => (k === j ? next : l)))
                    }
                  />
                </div>
              );
            })}
            {menu && (
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={full}
                onClick={() =>
                  replace([
                    ...rows,
                    { group: rows[0].group, label: "", url: "" },
                  ])
                }
              >
                添加子菜单
              </Button>
            )}
          </div>
        );
      })}
    </div>
  );
}

export function BottomEditor({
  site,
  pages,
  change,
}: {
  site: Site;
  pages: PageSummary[];
  change: (v: Partial<Site>) => void;
}) {
  const rows = site.bottom_links ?? defaultBottom;
  const save = (bottom_links: Links) => change({ bottom_links });
  return (
    <div className="bottom-editor grid gap-3 border-t pt-4">
      <div className="flex items-center justify-between">
        <strong>版权栏链接</strong>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={rows.length >= 24}
          onClick={() => save([...rows, { group: "", label: "", url: "" }])}
        >
          添加底部链接
        </Button>
      </div>
      {rows.map((link, i) => {
        const order = controls(rows, i, save, "bottom");
        return (
          <div
            key={i}
            {...order.drop}
            className="grid gap-2 rounded-xl border p-3"
          >
            <div className="flex items-center justify-between">
              链接 {i + 1}
              {order.buttons}
            </div>
            <LinkFields
              bottom
              pages={pages}
              link={link}
              change={(next) => save(rows.map((l, k) => (i === k ? next : l)))}
            />
          </div>
        );
      })}
    </div>
  );
}
