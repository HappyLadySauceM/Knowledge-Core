import type { PageInput } from "@/lib/api/types";
import { Markdown, ProjectFrame } from "./page-renderers";

// Sandboxed frames own their input. Forward only gestures that start at the bottom.
// 沙箱内的输入不会冒泡到父页面，只转发从底部开始的翻页手势。
const heroInput = `(() => {
  const enter = () => parent.postMessage("kc:hero-next", "*");
  function atEnd(event) {
    if (event.defaultPrevented || document.querySelector("dialog[open]")) return false;
    for (const el of event.composedPath()) {
      if (!(el instanceof Element)) continue;
      if (el.matches("input, textarea, select, [contenteditable=true]")) return false;
      if ((el === document.scrollingElement || /auto|scroll/.test(getComputedStyle(el).overflowY)) &&
          el.scrollHeight - el.clientHeight - el.scrollTop > 1) return false;
    }
    return true;
  }
  let last = -Infinity, lastDelta = 0, distance = 0, touch;
  addEventListener("wheel", event => {
    if (event.ctrlKey || event.shiftKey || Math.abs(event.deltaX) >= Math.abs(event.deltaY)) return;
    const gap = event.timeStamp - last;
    if (gap > 160 || event.deltaMode || lastDelta < 0 ||
        (gap >= 32 && event.deltaY >= 32 && event.deltaY >= lastDelta))
      distance = atEnd(event) ? 0 : -Infinity;
    last = event.timeStamp;
    lastDelta = event.deltaY;
    if (event.defaultPrevented || event.deltaY < 0) distance = -Infinity;
    distance += event.deltaY * (event.deltaMode ? 32 : 1);
    if (distance >= 32) {
      distance = -Infinity;
      if (event.cancelable) event.preventDefault();
      enter();
    }
  }, { passive: false });
  addEventListener("touchstart", event => {
    touch = event.touches.length === 1 && atEnd(event) ? event.touches[0] : null;
  }, { passive: true });
  addEventListener("touchend", event => {
    const end = event.changedTouches[0];
    if (touch && !event.defaultPrevented && touch.clientY - end.clientY >
        Math.max(36, Math.abs(touch.clientX - end.clientX))) enter();
    touch = null;
  });
  addEventListener("keydown", event => {
    if (!event.repeat && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey &&
        ["ArrowDown", "PageDown", " "].includes(event.key) &&
        !event.target.closest("button, a, [role=button]") && atEnd(event)) {
      event.preventDefault();
      enter();
    }
  });
})();`;

export function PageContent({
  page,
  posts,
  preview = false,
  hero = false,
  friendBlock,
}: {
  page: PageInput;
  posts?: { title: string; slug: string }[];
  preview?: boolean;
  hero?: boolean;
  friendBlock?: React.ReactNode;
}) {
  if (page.format === "markdown")
    return (
      <article className="custom-page">
        <h1>{page.title}</h1>
        <Markdown
          source={page.source}
          publicOnly
          posts={posts}
          friendBlock={friendBlock}
        />
      </article>
    );
  const height = preview
    ? "65dvh"
    : hero || page.layout === "standalone"
      ? "100dvh"
      : "80dvh";
  const input = hero && !preview ? heroInput : "";
  if (page.format === "bundle")
    return (
      <ProjectFrame
        key={page.source}
        source={page.source}
        title={page.title}
        preview={preview}
        height={height}
        heroInput={input}
      />
    );
  const source = page.source
    .replace(
      /(<img\s[^>]*?\bsrc\s*=\s*["']?)asset:([\da-f-]{36})(?=["'\s>])/gi,
      "$1/api/v1/files/$2/bytes?thumb=1600",
    )
    .replace(/asset:([\da-f-]{36})/gi, "/api/v1/files/$1/bytes");
  const policy =
    "default-src 'none'; base-uri 'none'; form-action 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src data:; connect-src 'none'; frame-src 'none'; worker-src 'none'";
  const doc =
    '<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="' +
    policy +
    '"><meta name="referrer" content="no-referrer"><style>body{margin:0;font-family:system-ui,sans-serif}img,video{max-width:100%}</style>' +
    (input ? `<script>${input}</script>` : "") +
    source;
  return (
    <iframe
      title={page.title || "页面预览"}
      sandbox="allow-scripts"
      referrerPolicy="no-referrer"
      className="block w-full border-0 bg-white"
      style={{ height }}
      srcDoc={doc}
    />
  );
}
