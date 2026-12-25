"use client";

import { homeFragments, symbols } from "./home-fragments";
import { usePathname } from "next/navigation";
import { ChevronDown } from "lucide-react";
import { useLayoutEffect, useRef } from "react";

export function HomeHeader({ children }: { children: React.ReactNode }) {
  const ref = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const header = ref.current!;
    function measure() {
      header.parentElement?.style.setProperty(
        "--nav-height",
        header.offsetHeight + "px",
      );
    }
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(header);
    return () => resize.disconnect();
  }, []);
  return <header ref={ref}>{children}</header>;
}

// Measure both layouts on the same controls so custom menus and wrapping keep their own paths.
// 用同一组控件测量两种布局，让自定义菜单和换行后的导航都有对应的运动路径。
function navigationParticles(stage: HTMLElement, header: HTMLElement) {
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const items = Array.from(
    header.querySelectorAll<HTMLElement>(
      ":scope > .wordmark, :scope > nav > *, :scope > div > :is(a, button, div)",
    ),
  ).filter((item) => item.offsetWidth && item.offsetHeight);
  const docked = stage.hasAttribute("data-docked");
  stage.removeAttribute("data-docked");
  const sourceInk = getComputedStyle(header).color;
  const before = items.map((item) => item.getBoundingClientRect());
  stage.setAttribute("data-docked", "");
  const after = items.map((item) => item.getBoundingClientRect());
  const targetInk = getComputedStyle(header).color;
  stage.toggleAttribute("data-docked", docked);

  const scale = Math.min(devicePixelRatio, 2);
  const width = document.documentElement.clientWidth;
  const height =
    Math.max(
      header.offsetHeight,
      ...after.map((rect) => rect.bottom),
      ...before.map((rect) => rect.bottom),
    ) + 120;
  canvas.width = width * scale;
  canvas.height = height * scale;
  canvas.style.height = height + "px";
  canvas.setAttribute("aria-hidden", "true");
  canvas.className = "nav-fragments";
  ctx.scale(scale, scale);
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  const fragments = before.flatMap((start, i) => {
    const end = after[i];
    return Array.from({ length: Math.ceil(start.width / 1.9) }, () => {
      const u = Math.random();
      const v = 0.26 + Math.random() * 0.48;
      return {
        x: start.left + start.width * u,
        y: start.top + start.height * v,
        tx: end.left + end.width * u,
        ty: end.top + end.height * v,
        dx: (Math.random() - 0.5) * 162,
        dy: Math.random() ** 2 * 122 - 22,
        delay: Math.random() * 0.12,
        glyph: symbols[Math.floor(Math.random() * symbols.length)],
      };
    });
  });
  function hide() {
    if (!canvas.isConnected) return;
    header.style.removeProperty("opacity");
    canvas.remove();
  }
  const paint = (t: number) => {
    if (!canvas.isConnected) stage.append(canvas);
    header.style.opacity = String(Math.max(0, 1 - Math.min(t, 1 - t) * 4));
    ctx.clearRect(0, 0, width, height);
    ctx.font = "bold 11px monospace";
    const blend = Math.max(0, Math.min(1, (t - 0.64) / 0.28));
    ctx.fillStyle = `color-mix(in srgb, ${sourceInk}, ${targetInk} ${blend * 100}%)`;
    ctx.shadowColor = "#16346399";
    ctx.shadowBlur = 2;
    for (const f of fragments) {
      const p = Math.min(1, Math.max(0, (t - f.delay) / 0.88));
      if (p === 0 || p === 1) continue;
      const spread = Math.sin(Math.PI * p);
      const move = p * p * (3 - 2 * p);
      ctx.globalAlpha = Math.min(0.95, spread * 3);
      ctx.fillText(
        f.glyph,
        f.x + (f.tx - f.x) * move + f.dx * spread,
        f.y + (f.ty - f.y) * move + f.dy * spread,
      );
    }
  };
  return { header, paint, hide };
}

export function HomeHero({
  intro,
  children,
}: {
  intro: React.ReactNode;
  children: React.ReactNode;
}) {
  const pathname = usePathname();
  const enabled =
    pathname === "/" ||
    pathname === "/categories" ||
    pathname.startsWith("/categories/");
  const hero = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const element = hero.current!;
    const container = stage.current!;
    if (!enabled) return;
    const restoration = history.scrollRestoration;
    history.scrollRestoration = "manual";
    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    const fragments = homeFragments(container, element);
    let height = element.offsetHeight;
    const returnThreshold = () => Math.min(360, height * 0.34);
    let frame = 0;
    let timer = 0;
    let fromFeed = scrollY >= height;
    let touching = false;
    let lastY = scrollY;
    let movingUp = false;
    let particles: ReturnType<typeof navigationParticles>;
    const canSnap = () => !reduced.matches && height <= innerHeight + 1;

    function update() {
      if (scrollY >= height) fromFeed = true;
      if (scrollY <= 0) fromFeed = false;
      const active = canSnap() && scrollY > 0 && scrollY < height;
      // One reversible mapping keeps the page and particles in sync on direction changes.
      // 页面与粒子共用同一条可逆的阻力曲线，换向时保持同步。
      const travel = fromFeed ? height - scrollY : scrollY;
      const offset = active
        ? (fromFeed ? -0.72 : 0.66) * travel * (1 - (travel / height) ** 2) ** 2
        : 0;
      if (offset) container.style.setProperty("--pull", offset + "px");
      else container.style.removeProperty("--pull");

      const progress = (scrollY - offset) / height;
      container.toggleAttribute("data-docked", progress >= 0.5);
      if (canSnap() && scrollY > 0) {
        const returning =
          (travel - returnThreshold()) / (height - returnThreshold());
        const burst =
          fromFeed && returning > 0 && returning < 1
            ? Math.sin(Math.PI * returning) ** 2
            : 0;
        fragments.paint(Math.min(1, progress), fromFeed, burst);
      } else fragments.clear();
      if (!active || progress <= 0 || progress >= 1) {
        particles?.hide();
        return;
      }
      const header = container.querySelector<HTMLElement>(
        ".with-hero > header",
      );
      if (!header || header.matches(":focus-within")) {
        particles?.hide();
        return;
      }
      if (particles?.header !== header) {
        particles?.hide();
        particles = navigationParticles(container, header);
      }
      particles?.paint(progress);
    }
    function cancel() {
      clearTimeout(timer);
      cancelAnimationFrame(frame);
      frame = 0;
    }
    function glide(target: number) {
      cancel();
      const start = scrollY;
      const distance = target - start;
      if (!canSnap()) {
        window.scrollTo(0, target);
        return;
      }
      const fraction = Math.min(1, Math.abs(distance) / height);
      const shortReturn = fromFeed === (target === height) && fraction <= 0.34;
      const duration = shortReturn
        ? 190 + 135 * fraction
        : 450 + 720 * fraction;
      const time = performance.now();
      function step(now: number) {
        if (scrollY !== lastY) {
          scroll();
          return;
        }
        const t = Math.max(0, Math.min(1, (now - time) / duration));
        const eased = shortReturn
          ? 1 - (1 - t) ** 2
          : t * t * (3 - 2 * t) + 0.65 * t * (1 - t) ** 2;
        window.scrollTo(0, start + distance * eased);
        lastY = scrollY;
        frame = t < 1 ? requestAnimationFrame(step) : 0;
        update();
      }
      frame = requestAnimationFrame(step);
    }
    function settle() {
      if (touching || frame || !canSnap() || scrollY <= 0 || scrollY >= height)
        return;
      const entryThreshold = Math.min(300, Math.max(180, height * 0.28));
      const returnToHero = fromFeed
        ? movingUp && height - scrollY > returnThreshold()
        : movingUp || scrollY < entryThreshold;
      glide(returnToHero ? 0 : height);
    }
    function scheduleSettle(delay: number) {
      clearTimeout(timer);
      if (touching || !canSnap() || scrollY <= 0 || scrollY >= height) return;
      timer = window.setTimeout(settle, delay);
    }
    function scroll() {
      // Native scrolling inside the sandboxed hero can interrupt a glide without a wheel event.
      // 沙箱大屏内的原生滚动可能直接改变位置，父窗口收不到滚轮事件。
      if (scrollY === lastY) return;
      cancel();
      const delta = scrollY - lastY;
      movingUp = delta < 0;
      lastY = scrollY;
      update();
      // Leave room between small wheel steps without delaying a decisive swipe.
      // 小幅慢滚时允许相邻输入累积，大幅滑动后尽快接续过渡。
      scheduleSettle(Math.abs(delta) < 40 ? 135 : 75);
    }
    function touchStart() {
      touching = true;
      cancel();
    }
    function touchEnd() {
      touching = false;
      scheduleSettle(45);
    }
    function enter(event: MouseEvent) {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey)
        return;
      event.preventDefault();
      glide(height);
    }
    const down = element.querySelector<HTMLAnchorElement>("a.hero-down")!;
    const resize = new ResizeObserver(() => {
      particles?.hide();
      particles = undefined;
      height = element.offsetHeight;
      update();
    });
    resize.observe(element);
    // Pagination replaces the links in place, while a category switch replaces the list.
    // 分页会原地替换文章链接，分类切换则会替换整个列表。
    let firstArticle = container.querySelector(".issues > .issue");
    const articles = new MutationObserver(() => {
      const next = container.querySelector(".issues > .issue");
      if (next === firstArticle) return;
      firstArticle = next;
      if (canSnap() && scrollY >= height) fragments.switchArticles();
    });
    articles.observe(container, { childList: true, subtree: true });
    container.addEventListener("focusin", update);
    reduced.addEventListener("change", update);
    update();
    down.addEventListener("click", enter);
    window.addEventListener("scroll", scroll);
    window.addEventListener("wheel", cancel, { passive: true });
    window.addEventListener("touchstart", touchStart, { passive: true });
    window.addEventListener("touchend", touchEnd);
    window.addEventListener("touchcancel", touchEnd);
    window.addEventListener("keydown", cancel);
    return () => {
      cancel();
      history.scrollRestoration = restoration;
      container.style.removeProperty("--pull");
      articles.disconnect();
      fragments.clear();
      particles?.hide();
      container.removeEventListener("focusin", update);
      resize.disconnect();
      reduced.removeEventListener("change", update);
      down.removeEventListener("click", enter);
      window.removeEventListener("scroll", scroll);
      window.removeEventListener("wheel", cancel);
      window.removeEventListener("touchstart", touchStart);
      window.removeEventListener("touchend", touchEnd);
      window.removeEventListener("touchcancel", touchEnd);
      window.removeEventListener("keydown", cancel);
    };
  }, [enabled]);

  return (
    <div
      className="home-stage"
      ref={stage}
      data-docked={enabled ? undefined : ""}
    >
      <div className="journal home-hero" ref={hero} hidden={!enabled}>
        {intro}
        <a className="hero-down" href="#feed" aria-label="向下浏览文章">
          <ChevronDown size={34} />
        </a>
      </div>
      {children}
    </div>
  );
}
