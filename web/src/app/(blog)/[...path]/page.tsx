import { graph, searchTitle } from "@/lib/discovery";
import { PageAnalytics } from "@/components/page-analytics";
import { cookies } from "next/headers";
import { BlogShell } from "@/components/blog-shell";
import { PageContent } from "@/components/page-content";
import { publishedSite } from "@/lib/pages";
import { pages, publicPage } from "@/lib/api/public";
import { FriendPage } from "@/components/friends";
import Link from "next/link";
import { notFound } from "next/navigation";
import {
  Search,
  ArrowUpRight,
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
} from "lucide-react";
import { colorFor, headings } from "@/lib/headings";
import { Markdown } from "@/components/page-renderers";
import { Discussion } from "@/components/discussion";
import {
  publicSite,
  friendLinks,
  publicArticle,
  terms,
  catalog,
  articleCards,
  origin,
  PublicAPIError,
} from "@/lib/api/public";
import type { Article } from "@/lib/api/types";
import type { Metadata } from "next";
export const dynamic = "force-dynamic";
type Props = {
  params: Promise<{ path?: string[] }>;
  searchParams: Promise<{ q?: string; page?: string }>;
};
const labels: Record<string, string> = {
  categories: "分类",
  tags: "标签",
  archives: "归档",
  links: "友链",
  search: "搜索",
};
import { Mosaic, Cover, date, href, file } from "@/components/blog-home";
import { Opening, ReadingTools } from "@/components/reading-tools";
import { Megaphone, CalendarDays, Clock3 } from "lucide-react";
async function post(slug: string) {
  try {
    return await publicArticle(slug);
  } catch (e) {
    if (e instanceof PublicAPIError && e.status === 404) notFound();
    throw e;
  }
}
async function loadPage(part: string, slug: string | undefined) {
  if (part === "links") {
    if (!(await pages()).some((p) => p.slug === "_links")) return null;
    return publicPage("_links");
  }
  if (part === "pages" && slug === "_links") notFound();
  if (part !== "pages") return null;
  if (!slug) notFound();
  try {
    return await publicPage(slug);
  } catch (e) {
    if (e instanceof PublicAPIError && e.status === 404) notFound();
    throw e;
  }
}
const pageSize = 8;

function Pagination({
  page,
  total,
  href,
}: {
  page: number;
  total: number;
  href: (n: number) => string;
}) {
  if (total < 2) return null;
  const first = Math.max(1, Math.min(page - 2, total - 4));
  return (
    <nav className="pagination" aria-label="文章分页">
      {page > 1 && (
        <>
          <Link
            prefetch={false}
            className="previous"
            href={href(page - 1)}
            aria-label="上一页"
            rel="prev"
          >
            <ChevronLeft />
          </Link>
          <Link
            prefetch={false}
            className="jump"
            href={href(1)}
            aria-label="第一页"
          >
            <ChevronsLeft />
          </Link>
        </>
      )}
      {Array.from({ length: Math.min(5, total) }, (_, i) => {
        const n = first + i;
        return (
          <Link
            prefetch={false}
            key={n}
            href={href(n)}
            aria-current={n === page ? "page" : undefined}
          >
            {n}
          </Link>
        );
      })}
      {page < total && (
        <>
          <Link
            prefetch={false}
            className="jump"
            href={href(total)}
            aria-label="最后一页"
          >
            <ChevronsRight />
          </Link>
          <Link
            prefetch={false}
            className="next"
            href={href(page + 1)}
            aria-label="下一页"
            rel="next"
          >
            <ChevronRight />
          </Link>
        </>
      )}
    </nav>
  );
}

function canonical(path: string[], page: string | undefined) {
  const base = "/" + path.map(encodeURIComponent).join("/");
  return (
    origin() +
    base +
    (page &&
    /^[0-9]{1,6}$/.test(page) &&
    Number(page) > 1 &&
    (!path.length || ["tags", "categories", "archives"].includes(path[0]))
      ? "?page=" + Number(page)
      : "")
  );
}
export async function generateMetadata({
  params,
  searchParams,
}: Props): Promise<Metadata> {
  const path = (await params).path || [],
    [part, slug] = path;
  const [site, a, page] = await Promise.all([
    publicSite(),
    part === "posts" && slug ? post(slug) : null,
    loadPage(part, slug),
  ]);
  const d = site.discovery;
  const title =
    page?.seo_title ||
    page?.title ||
    a?.seo_title ||
    a?.title ||
    labels[part] ||
    site.seo_title ||
    site.title;
  const full = part ? searchTitle(site, title) : title;
  const description =
    page?.seo_description ||
    a?.seo_description ||
    a?.summary ||
    site.seo_description ||
    site.description;
  const image = a?.cover || site.share_image_asset_id;
  const images = image ? [origin() + file(image) + "?thumb=1600"] : [];
  const url = canonical(path, (await searchParams).page);
  return {
    metadataBase: new URL(origin()),
    title: { absolute: full },
    description,
    robots: {
      index: !(
        part === "search" ||
        d?.no_index ||
        page?.no_index ||
        a?.no_index
      ),
      follow: true,
    },
    openGraph: {
      title: full,
      description,
      images,
      url,
      siteName: site.title,
      ...(a
        ? ({
            type: "article",
            publishedTime: a.published_at || undefined,
            tags: a.tags || [],
          } as const)
        : ({ type: "website" } as const)),
    },
    twitter: {
      card: image ? "summary_large_image" : "summary",
      title: full,
      description,
      images,
    },
    icons: site.icon ? { icon: file(site.icon) + "?thumb=160" } : undefined,
    alternates: {
      canonical: part === "search" ? undefined : url,
      types: { "application/rss+xml": "/rss.xml" },
    },
    verification: part
      ? undefined
      : {
          google: d?.google_verification || undefined,
          other: {
            ...(d?.bing_verification
              ? { "msvalidate.01": d.bing_verification }
              : {}),
            ...(d?.baidu_verification
              ? { "baidu-site-verification": d.baidu_verification }
              : {}),
          },
        },
  };
}
export default async function Blog({ params, searchParams }: Props) {
  const path = (await params).path || [],
    [part, slug] = path,
    query = await searchParams,
    q = part === "search" ? String(query.q || "").slice(0, 60) : "";
  if (
    path.length > 2 ||
    (part &&
      !Object.hasOwn(labels, part) &&
      part !== "posts" &&
      part !== "pages") ||
    ((part === "pages" || part === "posts") && !slug) ||
    (slug && ["archives", "search", "links"].includes(part))
  )
    notFound();
  const requestedPage = Math.max(1, parseInt(query.page || "1") || 1);
  const cardsNeeded =
    !part || (!!slug && (part === "categories" || part === "tags"));
  const cardsFor = (n: number) =>
    articleCards(
      (n - 1) * pageSize,
      pageSize,
      part === "categories" ? slug : "",
      part === "tags" ? slug : "",
    );
  const [config, all, names, directory, a, firstCards, custom] =
    await Promise.all([
      publicSite(),
      catalog(q, part !== "search"),
      terms(),
      pages(),
      part === "posts" ? post(slug) : null,
      cardsNeeded && requestedPage === 1 ? cardsFor(1) : null,
      loadPage(part, slug),
    ]);
  const site = publishedSite(config, directory);

  const shared = !part || ["categories", "tags", "archives"].includes(part);
  const friends =
    (part === "links" && !custom) ||
    (custom?.format === "markdown" && custom.source.includes("{{friends}}")) ||
    (!shared &&
      site.footer_links.some((link) => link.preview && link.url === "/links"))
      ? await friendLinks()
      : [];
  const content = custom ? (
    <PageContent
      page={custom}
      posts={all.map(({ title, slug }) => ({ title, slug }))}
      friendBlock={
        <FriendPage embedded site={site} friends={friends} origin={origin()} />
      }
    />
  ) : null;

  const signedIn = !shared && (await cookies()).has("__Host-kc_session");
  const name = (kind: string, key: string) =>
    names.find((v) => v.kind === kind && v.slug === key)?.name || key;
  const rows =
    slug && part !== "posts" && part !== "pages"
      ? all.filter((a) =>
          part === "tags" ? a.tags?.includes(slug) : a.category === slug,
        )
      : all;
  if (slug && part !== "posts" && part !== "pages" && !rows.length) notFound();
  const total = Math.ceil(rows.length / pageSize),
    page = Math.max(1, Math.min(total, parseInt(query.page || "1") || 1)),
    categories = names.filter(
      (t) => t.kind === "categories" && all.some((a) => a.category === t.slug),
    );
  const visibleRows = cardsNeeded
    ? (firstCards ?? (await cardsFor(page)))
    : rows.slice((page - 1) * pageSize, page * pageSize);
  const postLink = (a: Article) => (
    <Link prefetch={false} key={a.id} href={href(a)} className="issue">
      <Opening />
      <Cover a={a} />
      <div>
        <small>
          <b
            style={{
              color:
                names.find(
                  (t) => t.kind === "categories" && t.slug === a.category,
                )?.color || undefined,
            }}
          >
            {name("categories", a.category) || "随笔"}
          </b>{" "}
          {a.tags?.slice(0, 2).map((t) => (
            <span key={t}># {name("tags", t)}</span>
          ))}
        </small>
        <h2>{a.title}</h2>
        <p>
          {a.summary ||
            a.body.replace(/!\[[^\]]*\]\([^)]*\)|[#*_>]/g, "").slice(0, 100)}
        </p>
        <small>
          <CalendarDays size={14} />
          {date(a)}
          <Clock3 size={14} />
          {a.minutes || 1} 分钟阅读
        </small>
      </div>
    </Link>
  );
  const index = all.findIndex((v) => v.id === a?.id);
  const d = site.discovery;
  const url = canonical(path, query.page);
  const image = a?.cover || site.share_image_asset_id;
  const metadata = part !== "search" && (
    <>
      {d?.ga_enabled && d.measurement_id && (
        <PageAnalytics id={d.measurement_id} />
      )}
      {d?.geo_enabled && !d.no_index && !custom?.no_index && !a?.no_index && (
        <script
          type="application/ld+json"
          dangerouslySetInnerHTML={{
            __html: JSON.stringify(
              graph(
                site,
                origin(),
                url,
                custom?.title || a?.title || labels[part] || site.title,
                custom?.seo_description ||
                  a?.seo_description ||
                  site.seo_description ||
                  site.description,
                a,
                image ? origin() + file(image) + "?thumb=1600" : undefined,
              ),
            ).replaceAll("<", "\\u003c"),
          }}
        />
      )}
    </>
  );
  if (custom?.layout === "standalone")
    return (
      <>
        {metadata}
        {content}
      </>
    );
  const counts = new Map<string, number>();
  for (const v of all)
    for (const k of part === "tags" ? v.tags || [] : [v.category])
      if (k) counts.set(k, (counts.get(k) || 0) + 1);
  const pager = (n: number) =>
    "?" +
    new URLSearchParams({ page: String(n), ...(q ? { q } : {}) }) +
    "#articles";
  const listing = (shared || part === "search") && (
    <>
      {!part && (
        <>
          {site.announcement && (
            <div className="announcement">
              <Megaphone size={18} />
              {site.announcement}
            </div>
          )}
          <Mosaic site={site} all={all} names={names} />
        </>
      )}
      <div>
        {!part || (part === "categories" && slug) ? (
          <div className="category-tabs">
            <Link
              prefetch={false}
              aria-current={!part ? "page" : undefined}
              href="/"
              scroll={false}
            >
              最新文章
            </Link>
            {categories.map((t) => (
              <Link
                prefetch={false}
                key={t.slug}
                href={"/categories/" + encodeURIComponent(t.slug)}
                scroll={false}
                aria-current={t.slug === slug ? "page" : undefined}
              >
                {t.name}
              </Link>
            ))}
          </div>
        ) : (
          <h1 className="section-title">
            {slug ? name(part, slug) : labels[part] || "最新文章"}
            <small>{rows.length} 篇</small>
          </h1>
        )}
        {part === "search" && (
          <form className="lookup">
            <input
              placeholder="搜索文章…"
              aria-label="搜索文章"
              name="q"
              defaultValue={q}
              maxLength={60}
            />
            <button aria-label="搜索">
              <Search />
            </button>
          </form>
        )}
        {part === "archives" ? (
          <div className="timeline">
            {rows.map((v, i) => (
              <div key={v.id}>
                {date(rows[i - 1] || v).slice(0, 7) !== date(v).slice(0, 7) ||
                !i ? (
                  <h2 className="my-6" id={date(v).slice(0, 7)}>
                    {date(v).slice(0, 7)}
                  </h2>
                ) : null}
                <Link prefetch={false} className="archive" href={href(v)}>
                  {date(v)} {v.title}
                  <ArrowUpRight size={17} />
                </Link>
              </div>
            ))}
            {!rows.length && "暂无文章"}
          </div>
        ) : !slug && ["categories", "tags"].includes(part) ? (
          <div className="chips directory">
            {Array.from(counts, ([k, n]) => (
              <Link
                prefetch={false}
                key={k}
                style={{
                  color: colorFor(
                    k,
                    names.find((t) => t.kind === part && t.slug === k)?.color,
                  ),
                }}
                href={"/" + part + "/" + encodeURIComponent(k)}
              >
                {name(part, k)} · {n}
              </Link>
            ))}
            {!counts.size && "暂无内容"}
          </div>
        ) : (
          <>
            <section className="issues" id="articles">
              {visibleRows.map(postLink)}
            </section>
            {!rows.length && (
              <div className="empty">
                {q ? (
                  "没有找到相关文章"
                ) : (
                  <div className="journal-start">
                    <span aria-hidden="true">✳</span>
                    <h2>还没有发布文章</h2>
                    <p>文章发布后会出现在这里。</p>
                  </div>
                )}
              </div>
            )}
            <Pagination page={page} total={total} href={pager} />
          </>
        )}
      </div>
    </>
  );
  if (shared)
    return (
      <>
        {metadata}
        {listing}
      </>
    );
  return (
    <BlogShell
      site={site}
      signedIn={signedIn}
      slug={a?.slug}
      all={
        q &&
        site.footer_links.some(
          (l) => l.preview && (l.url === "/" || l.url === "/archives"),
        )
          ? await catalog()
          : all
      }
      names={names}
      directory={directory}
      friends={friends}
    >
      {metadata}
      {part === "links" && !custom ? (
        <FriendPage site={site} friends={friends} origin={origin()} />
      ) : custom ? (
        content
      ) : a ? (
        <div className="story">
          <article>
            <small>
              {site.nickname || site.title} · {date(a)} · 约{" "}
              {Math.max(1, Math.ceil(a.body.length / 450))} 分钟阅读{" "}
              {a.category && (
                <Link
                  prefetch={false}
                  href={"/categories/" + encodeURIComponent(a.category)}
                >
                  {name("categories", a.category)}
                </Link>
              )}
            </small>
            <h1>{a.title}</h1>
            <p className="intro">{a.summary}</p>
            {a.cover && <Cover a={a} hero />}
            <Markdown
              source={a.body}
              publicOnly
              posts={all.map(({ slug, title }) => ({ slug, title }))}
            />
            <div className="chips">
              {a.tags?.map((t) => (
                <Link
                  prefetch={false}
                  key={t}
                  style={{
                    color: colorFor(
                      t,
                      names.find((n) => n.kind === "tags" && n.slug === t)
                        ?.color,
                    ),
                  }}
                  href={"/tags/" + encodeURIComponent(t)}
                >
                  # {name("tags", t)}
                </Link>
              ))}
            </div>
            <nav className="neighbors">
              {all[index + 1] && (
                <Link prefetch={false} href={href(all[index + 1])}>
                  <Cover a={all[index + 1]} />
                  上一篇 · {all[index + 1].title}
                </Link>
              )}
              {index > 0 && (
                <Link prefetch={false} href={href(all[index - 1])}>
                  <Cover a={all[index - 1]} />
                  下一篇 · {all[index - 1].title}
                </Link>
              )}
            </nav>
            {a.category &&
              all.some((v) => v.id !== a.id && v.category === a.category) && (
                <section className="also">
                  <h3>相关阅读</h3>
                  <div>
                    {all
                      .filter((v) => v.id !== a.id && v.category === a.category)
                      .slice(0, 2)
                      .map((v) => (
                        <Link
                          prefetch={false}
                          key={v.id}
                          className="recent"
                          href={href(v)}
                        >
                          <Cover a={v} />
                          {v.title}
                        </Link>
                      ))}
                  </div>
                </section>
              )}
            <Discussion
              owner={{
                display_name: site.nickname || site.title,
                username: "",
                avatar: site.avatar ? file(site.avatar) : "",
                bio: site.bio,
                website: site.website,
                website_name: site.title,
                links: [],
              }}
              signedIn={signedIn}
              slug={a.slug}
              closed={site.closed || a.closed}
            />
          </article>
          <ReadingTools links={headings(a.body)} />
        </div>
      ) : (
        <div className="feed">{listing}</div>
      )}
    </BlogShell>
  );
}
