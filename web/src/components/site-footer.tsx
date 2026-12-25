"use client";
import { useState, type CSSProperties } from "react";
import { socialLinks, platforms } from "./social";
import { FaGithub } from "react-icons/fa6";
import { MediaImage } from "@/components/media-image";
import { file } from "./blog-home";
import Link from "next/link";
import { RefreshCw, ShieldCheck } from "lucide-react";
import type {
  Site,
  Friend,
  Article,
  Term,
  PageSummary,
  SiteLink,
} from "@/lib/api/types";

type FooterFriend = Pick<Friend, "id" | "name" | "url">;

export function SiteFooter({
  site,
  preview = false,
  friends = [],
  articles = [],
  terms = [],
  pages = [],
}: {
  site: Site;
  preview?: boolean;
  friends?: FooterFriend[];
  articles?: Pick<Article, "slug" | "title">[];
  terms?: Term[];
  pages?: PageSummary[];
}) {
  const groups = new Map<string, Site["footer_links"]>();
  for (const link of site.footer_links ?? []) {
    const name = (link.group ?? "").trim();
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name)!.push(link);
  }
  const year = new Date().getUTCFullYear();
  const start = site.founded_on?.slice(0, 4);
  const police = site.police_number?.replace(/\D/g, "");
  const socials = socialLinks(site).filter((item) => item.enabled);
  const portrait = site.avatar || site.logo_asset_id;
  const middle = Math.ceil(socials.length / 2);
  const avatar = (
    <span className="footer-portrait">
      {portrait ? (
        <MediaImage alt="" width={50} height={50} src={file(portrait)} />
      ) : (
        (site.nickname || site.title || "站").slice(0, 1)
      )}
    </span>
  );
  function renderLink(link: SiteLink, i: number) {
    const url = link.url;
    const anchor = (
      <a key={i} href={preview ? undefined : url}>
        {link.label}
      </a>
    );
    if (!link.preview) return anchor;
    if (url === "/links")
      return <Rotation key={i} friends={friends} title={link.label} />;
    const directory = url === "/categories" || url === "/tags";
    const entries = directory
      ? terms
          .filter((t) => "/" + t.kind === url)
          .slice(0, 3)
          .map((t) => ({
            name: t.name,
            url: url + "/" + encodeURIComponent(t.slug),
          }))
      : url === "/" || url === "/archives"
        ? articles.slice(0, 3).map((a) => ({
            name: a.title,
            url: "/posts/" + encodeURIComponent(a.slug),
          }))
        : [];
    const page = pages.find((p) => p.id === link.page_id);
    return (
      <div key={i} className="footer-preview grid min-w-0 gap-2">
        <strong>{anchor}</strong>
        {entries.map((row) => (
          <a key={row.url} href={preview ? undefined : row.url}>
            {row.name}
          </a>
        ))}
        {!entries.length && (
          <small className="line-clamp-3">
            {page?.seo_description ||
              page?.title ||
              (url === "/search" ? "搜索站内文章" : url)}
          </small>
        )}
      </div>
    );
  }
  const columns = Array.from(groups, ([name, links]) => (
    <div key={name}>
      {name && <strong>{name}</strong>}
      {links.map(renderLink)}
    </div>
  ));
  return (
    <div className="site-end" inert={preview}>
      <div className="social-row">
        {[socials.slice(0, middle), socials.slice(middle)].map((items, i) => (
          <div className="social-side" key={i}>
            {items.map(({ platform, label, url }, j) => {
              const [, Icon, color] = platforms[platform];
              return (
                <a
                  key={j}
                  className="social"
                  style={{ "--brand": color } as CSSProperties}
                  aria-label={label}
                  target="_blank"
                  rel="noopener noreferrer"
                  href={
                    preview
                      ? undefined
                      : platform === "email"
                        ? "mailto:" + url
                        : url
                  }
                >
                  <Icon size={16} />
                  <span aria-hidden>{label}</span>
                </a>
              );
            })}
          </div>
        ))}
        <span className="portrait-slot">{avatar}</span>
      </div>
      {columns.length > 0 && <div className="footer-links">{columns}</div>}
      <div className="footer-base">
        <div className="grid gap-2">
          <div>
            {site.copyright ||
              "© " +
                (start && start !== String(year) ? start + " – " : "") +
                year +
                " " +
                site.title}
          </div>
          {(site.icp_number || site.police_number) && (
            <div className="flex flex-wrap justify-center gap-x-5 gap-y-2 text-xs text-muted-foreground">
              {site.icp_number && (
                <a
                  href="https://beian.miit.gov.cn/"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {site.icp_number}
                </a>
              )}
              {site.police_number && (
                <a
                  className="inline-flex items-center gap-1"
                  href={
                    police
                      ? "https://beian.mps.gov.cn/#/query/webSearch?code=" +
                        police
                      : "https://beian.mps.gov.cn/"
                  }
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ShieldCheck size={14} />
                  {site.police_number}
                </a>
              )}
            </div>
          )}
        </div>
        {!!site.bottom_links?.length && (
          <div className="flex flex-wrap justify-center gap-5 text-sm">
            {site.bottom_links.map((l, i) => (
              <a key={i} href={preview ? undefined : l.url}>
                {l.label}
              </a>
            ))}
          </div>
        )}
        <a
          className="inline-flex items-center gap-1.5 rounded-full border bg-muted/50 px-3 py-1.5 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          href={
            preview
              ? undefined
              : "https://github.com/HappyLadySauceM/Knowledge-Core"
          }
          title="在 GitHub 上查看 Knowledge Core"
          target="_blank"
          rel="noopener noreferrer"
        >
          <FaGithub aria-hidden size={14} />由 Knowledge Core 驱动
        </a>
      </div>
    </div>
  );
}

function Rotation({
  friends,
  title,
}: {
  friends: FooterFriend[];
  title: string;
}) {
  const [start, set] = useState(0);
  const count = friends.length;
  return (
    <div className="friend-rotation">
      <strong className="flex items-center gap-2">
        <Link prefetch={false} href="/links">
          {title}
        </Link>
        {count > 3 && (
          <button
            type="button"
            aria-label="换一批友链"
            onClick={() => set((start + 3) % count)}
          >
            <RefreshCw size={16} />
          </button>
        )}
      </strong>
      <div key={start} className="rotation-list" aria-live="polite">
        {Array.from({ length: Math.min(count, 3) }, (_, i) => {
          const link = friends[(start + i) % count];
          return (
            <a
              href={link.url}
              target="_blank"
              rel="noopener noreferrer ugc"
              key={link.id}
            >
              {link.name}
            </a>
          );
        })}
      </div>
      <Link prefetch={false} href="/links">
        {count ? "更多" : "申请友链"}
      </Link>
    </div>
  );
}
