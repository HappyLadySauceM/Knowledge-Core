import {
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
import type { Article, Site, Term } from "@/lib/api/types";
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
export function Rail({ site, all, names }: Info) {
  const tags = names.filter(
    (t) => t.kind === "tags" && all.some((a) => a.tags?.includes(t.slug)),
  );
  const months = new Map<string, number>();
  for (const a of all) {
    const month = date(a).slice(0, 7);
    months.set(month, (months.get(month) || 0) + 1);
  }
  const since = site.founded_on || all.map(date).filter(Boolean).sort()[0];
  const days = since
    ? Math.max(
        0,
        Math.floor((new Date().getTime() - Date.parse(since)) / 86400000) + 1,
      )
    : 0;
  const words = all.reduce((n, a) => n + (a.word_count ?? 0), 0);
  const author = site.nickname || site.title;
  return (
    <aside className="rail">
      <section className="profile">
        {site.avatar ? (
          <MediaImage
            width={96}
            height={96}
            src={file(site.avatar)}
            alt={author}
          />
        ) : (
          <strong>{author.charAt(0)}</strong>
        )}
        <h2>{author}</h2>
        <p>{site.bio || site.description}</p>
        <div>
          <Link prefetch={false} href="/archives">
            文章<b>{all.length}</b>
          </Link>
          <Link prefetch={false} href="/categories">
            分类
            <b>{new Set(all.map((a) => a.category).filter(Boolean)).size}</b>
          </Link>
          <Link prefetch={false} href="/tags">
            标签<b>{tags.length}</b>
          </Link>
        </div>
        <div>
          {site.github && (
            <a href={site.github} aria-label="GitHub">
              <GitBranch />
            </a>
          )}
          {site.website && (
            <a href={site.website} aria-label="个人主页">
              <Globe />
            </a>
          )}
          <a href="/rss.xml">
            <Rss size={15} /> 订阅 RSS
          </a>
        </div>
      </section>
      {!!tags.length && (
        <section>
          <h3>
            <Tags />
            热门标签
          </h3>
          <div className="chips">
            {tags.map((t) => (
              <Link
                prefetch={false}
                style={{ color: colorFor(t.slug, t.color) }}
                key={t.slug}
                href={"/tags/" + t.slug}
              >
                # {t.name}
              </Link>
            ))}
          </div>
        </section>
      )}
      {!!all.length && (
        <>
          <section>
            <h3>
              <Clock3 />
              最近发布
            </h3>
            {all.slice(0, 4).map((a) => (
              <Link
                prefetch={false}
                className="recent"
                key={a.id}
                href={href(a)}
              >
                <Cover a={a} />
                {a.title}
              </Link>
            ))}
          </section>
          <section>
            <h3>
              <CalendarDays />
              文章归档
            </h3>
            {Array.from(months, ([m, n]) => (
              <Link
                prefetch={false}
                key={m}
                className="row"
                href={"/archives#" + m}
              >
                {m}
                <span>{n} 篇</span>
              </Link>
            ))}
          </section>
        </>
      )}
      <section aria-label="站点统计">
        <dl className="site-counts">
          <div>
            <dt>
              <FileText />
              文章总数
            </dt>
            <dd>{all.length.toLocaleString("zh-CN")}</dd>
          </div>
          <div>
            <dt>
              <Clock3 />
              建站天数
            </dt>
            <dd title={since}>{days.toLocaleString("zh-CN")} 天</dd>
          </div>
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
        </dl>
      </section>
    </aside>
  );
}
