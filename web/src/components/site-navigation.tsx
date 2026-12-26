"use client";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  House,
  FileText,
  Folder,
  Tags,
  Archive,
  Info,
  Link2,
  Search,
  User,
  Star,
  BookOpen,
  Rss,
  ChevronDown,
} from "lucide-react";
import type { SiteLink } from "@/lib/api/types";
import { navigationGroups } from "@/lib/pages";

const icons = {
  home: House,
  file: FileText,
  folder: Folder,
  tags: Tags,
  archive: Archive,
  info: Info,
  link: Link2,
  search: Search,
  user: User,
  star: Star,
  book: BookOpen,
  rss: Rss,
};
const auto: Record<string, keyof typeof icons> = {
  "/": "home",
  "/categories": "folder",
  "/tags": "tags",
  "/archives": "archive",
  "/links": "link",
  "/search": "search",
  "/rss.xml": "rss",
};

export function PageIcon({
  url,
  icon,
  size = 16,
}: {
  url: string;
  icon?: string;
  size?: number;
}) {
  const Icon = icons[(icon as keyof typeof icons) || auto[url]];
  return Icon ? <Icon size={size} /> : null;
}

// Keep the destination in this document only. Reloading the home URL should show the hero.
// 导航意图只在当前文档中有效，刷新首页时仍展示大屏。
let feedTarget = "";

function showFeed() {
  const stage = document.querySelector(".home-stage");
  if (!stage) return;
  // A child layout effect can run before the Hero subscribes.
  // 子组件的布局副作用可能早于大屏的事件订阅。
  stage.setAttribute("data-docked", "");
  stage.dispatchEvent(new Event("show-feed"));
  window.scrollTo(0, 0);
}

export function NavigationLink({
  href,
  ...props
}: Omit<React.ComponentProps<typeof Link>, "href"> & { href: string }) {
  const path = href.split("?")[0];
  const toFeed =
    !href.includes("#") &&
    (path === "/" ||
      path === "/categories" ||
      path.startsWith("/categories/") ||
      path === "/tags" ||
      path === "/archives");
  if (!toFeed) return <Link prefetch={false} {...props} href={href} />;
  return (
    <Link
      prefetch={false}
      {...props}
      href={href}
      scroll={false}
      onNavigate={(event) => {
        if (path !== location.pathname) {
          feedTarget = href;
          return;
        }
        if (href === location.pathname + location.search + location.hash)
          event.preventDefault();
        showFeed();
      }}
    />
  );
}

export function SiteNavigation({
  links,
  current: override,
  preview = false,
}: {
  links: SiteLink[];
  current?: string;
  preview?: boolean;
}) {
  const pathname = usePathname();
  const current =
    override ??
    (pathname.startsWith("/categories/")
      ? "/categories"
      : pathname.startsWith("/tags/")
        ? "/tags"
        : pathname);
  const [open, set] = useState("");
  const nav = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (preview) return;
    const target = feedTarget;
    feedTarget = "";
    if (
      target === location.pathname + location.search ||
      (current === "/categories" && !location.hash)
    )
      showFeed();
  }, [pathname, current, preview]);
  useEffect(() => {
    if (!open) return;
    function outside(e: PointerEvent) {
      if (!nav.current?.contains(e.target as Node)) set("");
    }
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const menu = nav.current?.querySelector<HTMLElement>(".menu-pop");
    if (!menu) return;
    function align() {
      if (!menu) return;
      menu.style.marginLeft = "";
      if (matchMedia("(max-width:760px)").matches) return;
      const bounds = menu.getBoundingClientRect();
      const dx = Math.max(
        12 - bounds.left,
        Math.min(0, document.documentElement.clientWidth - 12 - bounds.right),
      );
      menu.style.marginLeft = dx + "px";
    }
    align();
    const observer = new ResizeObserver(align);
    observer.observe(menu);
    window.addEventListener("resize", align);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", align);
    };
  }, [open]);
  function item(l: SiteLink, i: number) {
    const body = (
      <>
        <PageIcon url={l.url} icon={l.icon} />
        {l.label}
      </>
    );
    return preview ? (
      <span className="menu-item" key={i}>
        {body}
      </span>
    ) : (
      <NavigationLink
        className="menu-item"
        key={i}
        href={l.url}
        aria-current={current === l.url ? "page" : undefined}
        onClick={() => set("")}
      >
        {body}
      </NavigationLink>
    );
  }
  return (
    <nav
      ref={nav}
      className="site-menu"
      aria-label="主导航"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) set("");
      }}
      onMouseLeave={() => set("")}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.stopPropagation();
          nav.current
            ?.querySelector<HTMLButtonElement>('button[aria-expanded="true"]')
            ?.focus();
          set("");
        }
      }}
    >
      {navigationGroups(links).map((row, i) => {
        const name = row[0].group;
        if (!name) return item(row[0], i);
        const active = row.some((l) => l.url === current);
        return (
          <div
            className="menu-group"
            key={name}
            onPointerEnter={(e) => {
              if (
                e.pointerType === "mouse" &&
                matchMedia("(min-width:761px)").matches
              )
                set(name);
            }}
            onPointerLeave={(e) => {
              if (
                e.pointerType === "mouse" &&
                matchMedia("(min-width:761px)").matches
              )
                set("");
            }}
          >
            <button
              type="button"
              aria-expanded={open === name}
              data-active={active}
              onClick={(e) =>
                set(
                  open === name &&
                    (!e.detail ||
                      !matchMedia("(hover:hover) and (min-width:761px)")
                        .matches)
                    ? ""
                    : name,
                )
              }
            >
              {name}
              <ChevronDown size={14} />
            </button>
            {open === name && <div className="menu-pop">{row.map(item)}</div>}
          </div>
        );
      })}
    </nav>
  );
}
