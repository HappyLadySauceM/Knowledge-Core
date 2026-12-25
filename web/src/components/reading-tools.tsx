"use client";
import { useState, useEffect, useRef } from "react";
import { Search, ArrowUpRight, ListTree } from "lucide-react";
import { Modal } from "./ui/modal";
import Link, { useLinkStatus } from "next/link";
export function Opening() {
  const { pending } = useLinkStatus();
  return pending ? (
    <span
      className="absolute inset-0 grid place-items-center bg-black/40 text-white text-sm z-10"
      role="status"
    >
      正在打开文章…
    </span>
  ) : null;
}
import Image from "next/image";
import { MediaImage } from "@/components/media-image";
import type { Article } from "@/lib/api/types";
export function QuickSearch() {
  const [open, set] = useState(false);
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
      <button aria-label="搜索文章" onClick={() => set(true)}>
        <Search size={20} />
      </button>
      <Modal
        title="搜索文章"
        description="按标题、正文或标签查找 · Ctrl K"
        open={open}
        onClose={() => set(false)}
      >
        <form className="lookup" action="/search">
          <input
            aria-label="搜索文章"
            name="q"
            maxLength={60}
            placeholder="输入关键词…"
            required
          />
          <button>搜索</button>
        </form>
      </Modal>
    </>
  );
}
export function CoverImage({
  src,
  position,
  title,
  hero,
}: {
  src: string;
  position: string;
  title: string;
  hero: boolean;
}) {
  const layer = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(hero);
  const [failed, fail] = useState(false);
  useEffect(() => {
    if (near || !layer.current) return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          setNear(true);
          observer.disconnect();
        }
      },
      { rootMargin: "360px 0px" },
    );
    observer.observe(layer.current);
    return () => observer.disconnect();
  }, [near]);
  if (!src || failed) return <span className="missing-cover">{title[0]}</span>;
  const image = (
    <MediaImage
      fill
      edge={hero ? 1600 : 640}
      alt=""
      style={{ objectPosition: position || "center" }}
      src={src}
      decoding="async"
      loading={hero ? "eager" : "lazy"}
      onError={() => fail(true)}
    />
  );
  return (
    <div ref={layer} className="cover-layer">
      {near ? image : <noscript>{image}</noscript>}
    </div>
  );
}
export function Spotlight({
  posts,
}: {
  posts: Pick<Article, "title" | "cover" | "cover_position" | "slug">[];
}) {
  const [idx, show] = useState(0),
    [paused, pause] = useState(false);
  useEffect(() => {
    if (
      paused ||
      posts.length < 2 ||
      matchMedia("(prefers-reduced-motion: reduce)").matches
    )
      return;
    const timer = setInterval(() => show((n) => (n + 1) % posts.length), 7500);
    return () => clearInterval(timer);
  }, [paused, posts.length]);
  const a = posts[idx] || posts[0];
  if (!a) return <div className="features blank">期待第一篇文章</div>;
  return (
    <section
      className="features"
      onMouseEnter={() => pause(true)}
      onMouseLeave={() => pause(false)}
      onFocus={() => pause(true)}
      onBlur={() => pause(false)}
    >
      <Link prefetch={false} href={"/posts/" + a.slug} key={a.slug}>
        <Opening />
        {a.cover && (
          <CoverImage
            src={"/api/v1/files/" + a.cover + "/bytes"}
            position={a.cover_position || "center"}
            title={a.title}
            hero={false}
          />
        )}
        <div>
          <span>✦ 精选文章</span>
          <h2>
            {a.title}
            <ArrowUpRight />
          </h2>
        </div>
      </Link>
      {posts.length > 1 && (
        <div className="dots">
          {posts.map((p, i) => (
            <button
              key={p.slug}
              aria-label={"精选 · " + p.title}
              aria-pressed={idx === i}
              onClick={() => show(i)}
            />
          ))}
        </div>
      )}
    </section>
  );
}
export function ReadingTools({
  links,
}: {
  links: { id: string; text: string; level: number }[];
}) {
  const [copied, copy] = useState("复制链接"),
    [toc, menu] = useState(false);
  const [active, set] = useState(""),
    [src, zoom] = useState(""),
    [percent, progress] = useState(0);
  useEffect(() => {
    const headings = [
      ...document.querySelectorAll<HTMLElement>(
        ".story .reading :is(h1,h2,h3,h4,h5,h6)",
      ),
    ];
    const update = () => {
      set(
        headings.filter((h) => h.getBoundingClientRect().top <= 120).at(-1)
          ?.id ||
          headings[0]?.id ||
          "",
      );
      progress(
        Math.min(
          100,
          (100 * scrollY) /
            Math.max(1, document.documentElement.scrollHeight - innerHeight),
        ),
      );
    };
    const open = (e: MouseEvent) => {
      if (
        e.target instanceof HTMLImageElement &&
        e.target.closest(".story article") &&
        !e.target.closest("a")
      )
        zoom(e.target.dataset.original || e.target.src);
    };
    update();
    window.addEventListener("scroll", update);
    document.addEventListener("click", open);
    return () => {
      window.removeEventListener("scroll", update);
      document.removeEventListener("click", open);
    };
  }, []);
  return (
    <>
      <div className="read-actions">
        {!!links.length && <button onClick={() => menu(true)}>目录</button>}
        <button
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(location.href);
              copy("已复制");
            } catch {
              copy("复制失败");
            }
            setTimeout(() => copy("复制链接"), 1800);
          }}
        >
          {copied}
        </button>
        <button
          onClick={() =>
            window.scrollTo({
              top: 0,
              behavior: matchMedia("(prefers-reduced-motion: reduce)").matches
                ? "auto"
                : "smooth",
            })
          }
        >
          ↑ 顶部
        </button>
      </div>
      <Modal
        open={toc}
        title="文章目录"
        description="点击标题跳转"
        onClose={() => menu(false)}
      >
        {links.map((h) => (
          <a key={h.id} href={"#" + h.id} onClick={() => menu(false)}>
            {h.text}
          </a>
        ))}
      </Modal>
      <div className="read-meter" style={{ width: percent + "%" }} />
      {links.length > 0 && (
        <aside>
          <h3>
            <ListTree size={18} />
            文章目录
          </h3>
          {links.map((h, i) => (
            <a
              key={i}
              aria-current={h.id === active ? "location" : undefined}
              href={"#" + h.id}
              style={{ paddingLeft: 10 + Math.max(0, h.level - 2) * 12 }}
            >
              {h.text}
            </a>
          ))}
        </aside>
      )}
      <Modal
        open={!!src}
        title="查看图片"
        description="按 Esc 退出"
        wide
        onClose={() => zoom("")}
      >
        {src && (
          <Image
            unoptimized
            width={1400}
            height={840}
            src={src}
            alt="放大图片"
            className="max-h-[65vh] object-contain"
          />
        )}
      </Modal>
    </>
  );
}
