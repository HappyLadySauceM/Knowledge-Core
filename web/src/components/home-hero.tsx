"use client";

import { homeFragments } from "./home-fragments";
import { scatter } from "./home-card-particles";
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
  const width = document.documentElement.clientWidth;
  const headerHeight = header.offsetHeight;
  stage.removeAttribute("data-docked");
  const sourceInk = getComputedStyle(header).color;
  const before = items.map((item) => item.getBoundingClientRect());
  stage.setAttribute("data-docked", "");
  const after = items.map((item) => item.getBoundingClientRect());
  const targetInk = getComputedStyle(header).color;
  stage.toggleAttribute("data-docked", docked);

  const scale = Math.min(devicePixelRatio, 2);
  const height =
    Math.max(
      headerHeight,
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
        ...scatter(),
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
  animations,
  intro,
  children,
}: {
  animations: boolean;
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
    const header = container.querySelector<HTMLElement>(".with-hero > header")!;
    const content = container.querySelectorAll<HTMLElement>(
      ".with-hero > :is(main, footer)",
    );
    const down = element.querySelector<HTMLAnchorElement>(".hero-down")!;
    const restoration = history.scrollRestoration;
    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    const fragments = animations ? homeFragments(container, element) : null;
    let feed =
      container.hasAttribute("data-docked") ||
      location.pathname !== "/" ||
      !!location.hash ||
      history.state?.kcFeed === performance.timeOrigin;
    let frame = 0;
    let particles: ReturnType<typeof navigationParticles>;
    let lastWheel = -Infinity;
    let lastDelta = 0;
    let distance = 0;
    let firstUp = false;
    let atTop = scrollY <= 0;
    let touch: Touch | undefined;

    function finish(keepEntrances = false) {
      firstUp = false;
      if (frame) window.scrollTo(0, 0);
      cancelAnimationFrame(frame);
      frame = 0;
      particles?.hide();
      particles = undefined;
      fragments?.clear(keepEntrances);
      container.removeAttribute("data-turning");
      container.toggleAttribute("data-docked", feed);
      element.inert = feed;
      header.inert = false;
      content.forEach((item) => {
        item.inert = !feed;
      });
      history.scrollRestoration = feed ? restoration : "manual";
      if (fragments && !reduced.matches) {
        if (feed) fragments.enterFeed();
        else fragments.prewarm();
      }
      // Restore the same view on history traversal, but show the Hero on a new document.
      // 历史导航恢复原视图，刷新产生新文档时仍显示大屏。
      if ((history.state?.kcFeed === performance.timeOrigin) !== feed)
        history.replaceState(
          { ...history.state, kcFeed: feed ? performance.timeOrigin : null },
          "",
        );
    }

    function turn() {
      if (frame) return;
      feed = !feed;
      window.scrollTo(0, 0);
      touch = undefined;
      distance = -Infinity;
      if (!fragments || reduced.matches) {
        finish();
        return;
      }
      container.setAttribute("data-turning", "");
      header.inert = element.inert = true;
      if (!feed)
        content.forEach((item) => {
          item.inert = true;
        });
      particles = navigationParticles(container, header);
      const paint = fragments.transition(feed);
      const start = performance.now();
      // Limit queued GPU work above 240 Hz. Keep the timeline independent of frame count.
      // 超过 240 Hz 时限制提交给 GPU 的工作量，动画进度始终按时间计算。
      const interval = 1000 / 240;
      let next = start;
      function step(now: number) {
        const t = Math.max(0, (now - start) / 1000);
        if (t >= 1) {
          finish(feed);
          return;
        }
        if (now + 0.3 < next) {
          frame = requestAnimationFrame(step);
          return;
        }
        next = Math.max(next + interval, now + interval - 0.3);
        const progress = feed ? t : 1 - t;
        container.toggleAttribute("data-docked", progress >= 0.5);
        paint(progress, now);
        particles?.paint(progress);
        frame = requestAnimationFrame(step);
      }
      step(start);
    }

    function showFeed() {
      feed = true;
      finish();
    }
    function interrupt() {
      if (frame || reduced.matches) finish();
    }
    function blocked(event: Event) {
      return (
        frame ||
        event.defaultPrevented ||
        document.querySelector("dialog[open]") ||
        document.body.hasAttribute("data-scroll-locked") ||
        (event.target instanceof Element &&
          event.target.closest(
            "input, textarea, select, [contenteditable=true], [role=dialog], .menu-pop",
          ))
      );
    }
    function atEdge(event: Event) {
      if (blocked(event) || event.target instanceof HTMLIFrameElement)
        return false;
      if (
        feed
          ? scrollY > 0
          : element.scrollTop + element.clientHeight < element.scrollHeight - 1
      )
        return false;
      for (const item of event.composedPath()) {
        if (
          item instanceof Element &&
          item !== document.scrollingElement &&
          (feed
            ? item.scrollTop > 0
            : item.scrollTop + item.clientHeight < item.scrollHeight - 1) &&
          /auto|scroll/.test(getComputedStyle(item).overflowY)
        )
          return false;
      }
      return true;
    }
    function scrollGesture() {
      if (feed && !firstUp) {
        firstUp = true;
        return;
      }
      turn();
    }
    function wheel(event: WheelEvent) {
      if (
        event.ctrlKey ||
        event.shiftKey ||
        Math.abs(event.deltaY) <= Math.abs(event.deltaX)
      )
        return;
      // A passive wheel event may already see the destination of a scroll to the top.
      // 被动滚轮事件可能已读到到顶后的位置，结合上一帧排除这次滚动。
      const startedAtTop = atTop;
      atTop = scrollY <= 0;
      if (feed && (!startedAtTop || !atTop || event.deltaY > 0)) {
        firstUp = false;
        distance = -Infinity;
        lastWheel = -Infinity;
        return;
      }
      const delta = feed ? -event.deltaY : event.deltaY;
      const gap = event.timeStamp - lastWheel;
      // Pixel-mode mice can send distinct ticks well inside the trackpad idle interval.
      // 像素模式的鼠标也会在触控板惯性尚未超时的间隔内发出独立刻度。
      const tick =
        event.deltaMode !== 0 ||
        (gap >= 32 && delta >= 32 && delta >= lastDelta);
      if (gap > 160 || tick || delta * lastDelta < 0)
        distance = atEdge(event) ? 0 : -Infinity;
      lastWheel = event.timeStamp;
      lastDelta = delta;
      if (delta <= 0 || frame || distance === -Infinity) return;
      distance += delta * (event.deltaMode ? 32 : 1);
      if (distance >= 32 && atEdge(event)) {
        // Consume the whole gesture, including momentum after the first upward scroll.
        // 第一次上滚后，后续惯性仍属于同一个手势。
        distance = -Infinity;
        scrollGesture();
      }
    }
    function touchStart(event: TouchEvent) {
      touch =
        event.touches.length === 1 && atEdge(event)
          ? event.touches[0]
          : undefined;
    }
    function touchMove(event: TouchEvent) {
      if (!touch) return;
      const point = event.touches[0];
      const dy = (touch.clientY - point.clientY) * (feed ? -1 : 1);
      if (dy < 0 || Math.abs(touch.clientX - point.clientX) > dy) {
        touch = undefined;
        return;
      }
      if (event.cancelable) event.preventDefault();
    }
    function touchEnd(event: TouchEvent) {
      if (!touch || event.defaultPrevented) return;
      const end = event.changedTouches[0];
      const dy = (touch.clientY - end.clientY) * (feed ? -1 : 1);
      if (dy > Math.max(36, Math.abs(touch.clientX - end.clientX)))
        scrollGesture();
      touch = undefined;
    }
    function key(event: KeyboardEvent) {
      if (
        event.repeat ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        (event.target instanceof Element &&
          event.target.closest("button, [role=button]"))
      )
        return;
      const keys = feed ? ["ArrowUp", "PageUp"] : ["ArrowDown", "PageDown"];
      const space = event.key === " " && event.shiftKey === feed;
      if ((space || keys.includes(event.key)) && atEdge(event)) {
        event.preventDefault();
        turn();
      }
    }
    function message(event: MessageEvent) {
      if (
        event.data === "kc:hero-next" &&
        !feed &&
        !blocked(event) &&
        event.source === element.querySelector("iframe")?.contentWindow
      )
        turn();
    }
    function enter(event: MouseEvent) {
      if (
        feed ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      event.preventDefault();
      turn();
    }
    function scroll() {
      atTop = scrollY <= 0;
      if (!atTop) firstUp = false;
    }
    function hash() {
      if (location.hash) showFeed();
    }

    let firstArticle = container.querySelector(".issues > .issue");
    const articles = new MutationObserver(() => {
      const next = container.querySelector(".issues > .issue");
      if (next === firstArticle) return;
      firstArticle = next;
      if (feed && !frame && !reduced.matches) fragments?.enterFeed(true);
    });
    if (fragments)
      articles.observe(container, { childList: true, subtree: true });
    container.setAttribute("data-ready", "");
    if (!feed) window.scrollTo(0, 0);
    finish();
    const listeners = new AbortController();
    const { signal } = listeners;
    reduced.addEventListener("change", interrupt, { signal });
    container.addEventListener("show-feed", showFeed, { signal });
    if (fragments)
      container.addEventListener("focusin", fragments.focus, { signal });
    down.addEventListener("click", enter, { signal });
    window.addEventListener("hashchange", hash, { signal });
    window.addEventListener("resize", interrupt, { signal });
    window.addEventListener("message", message, { signal });
    window.addEventListener("scroll", scroll, { signal });
    window.addEventListener("wheel", wheel, { passive: true, signal });
    window.addEventListener("touchstart", touchStart, {
      passive: true,
      signal,
    });
    window.addEventListener("touchmove", touchMove, { passive: false, signal });
    window.addEventListener("touchend", touchEnd, { signal });
    window.addEventListener("keydown", key, { signal });
    return () => {
      listeners.abort();
      history.scrollRestoration = restoration;
      cancelAnimationFrame(frame);
      articles.disconnect();
      fragments?.dispose();
      particles?.hide();
      header.inert = element.inert = false;
      content.forEach((item) => {
        item.inert = false;
      });
      container.removeAttribute("data-ready");
      container.removeAttribute("data-turning");
    };
  }, [enabled, animations]);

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
