import {
  Star,
  Link2,
  BookOpen,
  User,
  ChartColumn,
  ImageIcon,
  Code,
  Server,
  Coffee,
  Terminal,
  Layers,
  Folder,
  ChevronRight,
  Tags,
  Clock3,
  FileText,
  Type,
  CalendarDays,
  Rss,
  Globe,
  GitBranch,
  Braces,
  Command,
  Atom,
  Hash,
  Box,
  Database,
  PenTool,
} from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { defaults } from "@/lib/sidebar";
import { SidebarScope } from "./sidebar-scope";
import type { SidebarItem, Article, Site, Term } from "@/lib/api/types";
import { MediaImage } from "@/components/media-image";
import Link from "next/link";
import { colorFor } from "@/lib/headings";
import { CoverImage, Spotlight } from "./reading-tools";
export const file = (id: string) =>
  "/api/v1/files/" + encodeURIComponent(id) + "/bytes";
export const date = (a: Article) => a.published_at?.slice(0, 10) || "";
export const href = (a: Article) => "/posts/" + encodeURIComponent(a.slug);
export function Cover({ a, hero = false }: { a: Article; hero?: boolean }) {
  return (
    <div className={hero ? "cover hero-photo" : "cover"}>
      <CoverImage
        key={a.cover}
        src={a.cover ? file(a.cover) : ""}
        position={a.cover_position || "center"}
        title={a.title}
        hero={hero}
      />
    </div>
  );
}
type Info = { site: Site; all: Article[]; names: Term[] };
export function Mosaic({ site, all, names }: Info) {
  const tiles = names
    .filter(
      (x) =>
        x.kind === "categories" &&
        x.priority &&
        all.some((a) => a.category === x.slug),
    )
    .sort((a, b) => a.priority - b.priority)
    .slice(0, 3);
  const featured = all
    .filter((a) => a.featured > 0)
    .sort((a, b) => a.featured - b.featured)
    .slice(0, 3);
  const icons: Record<string, typeof Code> = {
    Code,
    Server,
    Coffee,
    Terminal,
    Layers,
  };
  return (
    <div className="mosaic">
      <div className="welcome">
        <div className="slogan">
          <div>
            <h1>{site.slogan || site.title}</h1>
            <p>{site.subtitle || site.description}</p>
          </div>
          <div className="stickers" aria-hidden>
            {[
              Hash,
              Command,
              Box,
              PenTool,
              GitBranch,
              Atom,
              Terminal,
              Layers,
              Braces,
              Database,
              Code,
              Server,
            ].map((Icon, i) => (
              <i key={i}>
                <Icon />
              </i>
            ))}
          </div>
        </div>
        {tiles.length > 0 && (
          <div className="shortcuts">
            {tiles.map((t) => {
              const Icon = icons[t.icon] || Folder;
              return (
                <Link
                  prefetch={false}
                  key={t.slug}
                  href={"/categories/" + t.slug}
                  style={{ backgroundColor: t.color || "var(--primary)" }}
                >
                  {t.name}
                  <ChevronRight size={16} />
                  <Icon />
                </Link>
              );
            })}
          </div>
        )}
      </div>
      <Spotlight
        posts={(featured.length ? featured : all.slice(0, 1)).map(
          ({ title, slug, cover, cover_position }) => ({
            title,
            slug,
            cover,
            cover_position,
          }),
        )}
      />
    </div>
  );
}
const symbols = {
  tags: Tags,
  clock: Clock3,
  calendar: CalendarDays,
  star: Star,
  link: Link2,
  book: BookOpen,
  user: User,
  chart: ChartColumn,
  image: ImageIcon,
};
const cardIcons = {
  profile: User,
  tags: Tags,
  recent: Clock3,
  archives: CalendarDays,
  stats: ChartColumn,
  markdown: BookOpen,
  image: ImageIcon,
  links: Link2,
};
function destination(url: string) {
  return /^(?:\/(?![/\\])|https:\/\/)/i.test(url) ? url : undefined;
}
function Profile({
  site,
  w,
  counts,
}: {
  site: Site;
  w: SidebarItem;
  counts: number[];
}) {
  const data = w.custom ? w : site;
  const author = data.nickname || site.title;
  const color = w.color || "#548cff";
  const background =
    w.background === "solid"
      ? color
      : w.background === "gradient"
        ? "linear-gradient(135deg," +
          color +
          "," +
          (w.end_color || "#4158e8") +
          ")"
        : w.background === "image" && w.image
          ? 'linear-gradient(#0004,#0005),url("' +
            file(w.image) +
            '") center/cover'
          : undefined;
  const show = (k: string) => !w.hide?.includes(k);
  const stats = ["archives", "categories", "tags"].map(
    (k, i) =>
      show(k) && (
        <Link key={k} prefetch={false} href={"/" + k}>
          {["文章", "分类", "标签"][i]}
          <b>{counts[i]}</b>
        </Link>
      ),
  );
  const github = show("github") && data.github && destination(data.github);
  const website = show("website") && data.website && destination(data.website);
  return (
    <section className="profile" style={{ background }}>
      <Heading w={w} />
      {show("avatar") &&
        (data.avatar ? (
          <MediaImage
            width={96}
            height={96}
            src={file(data.avatar)}
            alt={author}
          />
        ) : (
          <strong>{author.charAt(0)}</strong>
        ))}
      {show("name") && <h2>{author}</h2>}
      {show("bio") && <p>{data.bio || (w.custom ? "" : site.description)}</p>}
      {stats.some(Boolean) && <div>{stats}</div>}
      {(github || website || show("button")) && (
        <div className="profile-actions">
          {github && (
            <a href={github} aria-label="GitHub">
              <GitBranch />
            </a>
          )}
          {website && (
            <a href={website} aria-label="个人主页">
              <Globe />
            </a>
          )}
          {show("button") && (
            <a href={destination(w.url || "/rss.xml")}>
              <Rss size={15} />
              {w.button || "订阅 RSS"}
            </a>
          )}
        </div>
      )}
    </section>
  );
}
function Heading({ w }: { w: SidebarItem }) {
  const Icon = symbols[w.icon as keyof typeof symbols] || cardIcons[w.type];
  return w.title ? (
    <h3>
      {w.icon !== "none" && <Icon />}
      {w.title}
    </h3>
  ) : null;
}
export function Rail({
  site,
  all,
  names,
  preview,
}: { preview?: { page: string; mobile: boolean } } & Info) {
  const counts = new Map<string, number>();
  for (const a of all)
    for (const tag of a.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  const tags = names.filter((t) => t.kind === "tags" && counts.has(t.slug));
  const categories = new Set(all.map((a) => a.category).filter(Boolean)).size;
  function content(w: SidebarItem) {
    const show = (key: string) => !w.hide?.includes(key);
    const limit = w.limit || undefined;
    switch (w.type) {
      case "tags": {
        const list = tags.filter(
          (t) => !w.tags?.length || w.tags.includes(t.slug),
        );
        if (w.sort === "name")
          list.sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
        if (w.sort === "count")
          list.sort((a, b) => counts.get(b.slug)! - counts.get(a.slug)!);
        return list.length ? (
          <div className="chips">
            {list.slice(0, limit).map((t) => (
              <Link
                prefetch={false}
                key={t.slug}
                href={"/tags/" + t.slug}
                style={{
                  color: show("color") ? colorFor(t.slug, t.color) : undefined,
                }}
              >
                # {t.name}
              </Link>
            ))}
          </div>
        ) : null;
      }
      case "recent": {
        const rows = all
          .filter((a) => !w.category || w.category === a.category)
          .slice(0, limit);
        return rows.length
          ? rows.map((a) => (
              <Link
                prefetch={false}
                className="recent"
                key={a.id}
                href={href(a)}
              >
                {show("cover") && <Cover a={a} />}
                <span>
                  {a.title}
                  {w.show_date && <small className="block">{date(a)}</small>}
                </span>
              </Link>
            ))
          : null;
      }
      case "archives": {
        const periods = new Map<string, { anchor: string; n: number }>();
        for (const a of all) {
          const anchor = date(a).slice(0, 7);
          const period = w.yearly ? anchor.slice(0, 4) : anchor;
          const value = periods.get(period) ?? { anchor, n: 0 };
          value.n++;
          periods.set(period, value);
        }
        return periods.size
          ? Array.from(periods)
              .slice(0, limit)
              .map(([m, v]) => (
                <Link
                  prefetch={false}
                  className="row"
                  key={m}
                  href={"/archives#" + v.anchor}
                >
                  {m}
                  {show("count") && <span>{v.n} 篇</span>}
                </Link>
              ))
          : null;
      }
      case "stats": {
        const since =
          site.founded_on || all.map(date).filter(Boolean).sort()[0];
        const days = since
          ? Math.max(
              0,
              Math.floor(
                (new Date().getTime() - Date.parse(since)) / 86400000,
              ) + 1,
            )
          : 0;
        const words = all.reduce((n, a) => n + (a.word_count ?? 0), 0);
        if (!["posts", "days", "words"].some(show)) return null;
        return (
          <dl className="site-counts">
            {show("posts") && (
              <div>
                <dt>
                  <FileText />
                  文章总数
                </dt>
                <dd>{all.length.toLocaleString("zh-CN")}</dd>
              </div>
            )}
            {show("days") && (
              <div>
                <dt>
                  <Clock3 />
                  建站天数
                </dt>
                <dd title={since}>{days.toLocaleString("zh-CN")} 天</dd>
              </div>
            )}
            {show("words") && (
              <div>
                <dt>
                  <Type />
                  全站字数
                </dt>
                <dd title={words.toLocaleString("zh-CN") + " 字"}>
                  {all.some((a) => a.word_count == null)
                    ? "—"
                    : words >= 1000
                      ? (words / 1000).toFixed(1) + "k"
                      : words}
                </dd>
              </div>
            )}
          </dl>
        );
      }
      case "markdown":
        return w.markdown?.trim() ? (
          <div className="rail-markdown">
            <Markdown skipHtml remarkPlugins={[remarkGfm]}>
              {w.markdown}
            </Markdown>
          </div>
        ) : null;
      case "image": {
        if (!w.image) return null;
        const img = (
          <span className="rail-image relative block overflow-hidden rounded-lg">
            <MediaImage
              src={file(w.image)}
              alt={w.alt || w.title || ""}
              width={640}
              height={480}
              className="h-auto w-full"
            />
          </span>
        );
        return w.url ? <a href={destination(w.url)}>{img}</a> : img;
      }
      case "links":
        return w.links?.length
          ? w.links.map((l, i) => (
              <a className="row" key={i} href={destination(l.url)}>
                {l.label}
                <ChevronRight size={16} />
              </a>
            ))
          : null;
    }
  }
  const rows = (site.sidebar ?? defaults).map((w) => {
    if (
      w.disabled ||
      (preview &&
        (w.exclude?.includes(preview.page) ||
          (preview.mobile ? w.desktop_only : w.mobile_only)))
    )
      return null;
    const body = content(w);
    if (!body && w.type !== "profile") return null;
    const card =
      w.type === "profile" ? (
        <Profile
          w={w}
          site={site}
          counts={[all.length, categories, tags.length]}
        />
      ) : (
        <section
          aria-label={w.type === "stats" ? w.title || "站点统计" : undefined}
        >
          <Heading w={w} />
          {body}
        </section>
      );
    const item = (
      <div
        key={w.id}
        className={
          "rail-item " +
          (preview
            ? ""
            : w.mobile_only
              ? "mobile-only"
              : w.desktop_only
                ? "desktop-only"
                : "")
        }
      >
        {card}
      </div>
    );
    return !preview && w.exclude?.length ? (
      <SidebarScope key={w.id} exclude={w.exclude}>
        {item}
      </SidebarScope>
    ) : (
      item
    );
  });
  return rows.some(Boolean) ? <aside className="rail">{rows}</aside> : null;
}
