import type { PageInput } from "./api/types";

export const heroSlug = "home-hero";

export function defaultHero(title: string, subtitle = ""): PageInput {
  const escape = (s: string) =>
    s.replaceAll("&", "&amp;").replaceAll("<", "&lt;");
  return {
    title: "首页大屏",
    slug: heroSlug,
    format: "html",
    layout: "standalone",
    no_index: true,
    source: `<style>
  body {
    display: grid;
    place-items: center;
    min-height: 100svh;
    background: linear-gradient(#56a8c1, #98d6dc 50%, #f4cfaa 65%, #589cae);
    position: relative;
    isolation: isolate;
    overflow: clip;
    color: white;
    text-align: center;
    text-shadow: 0 2px 8px #122b4e88;
    overflow-wrap: anywhere;
  }
  body::before, .valley { position: absolute; inset: 0; width: 100%; height: 100%; z-index: -1; }
  .valley { object-fit: cover; z-index: -2; }
  body::before { content: ""; background: linear-gradient(#15375c35, #173a5510 30%, #173a5536 52%, transparent 80%); }
  section { width: min(88vw, 920px); }
  h1 { font-size: clamp(32px, 3vw, 44px); margin: 0; letter-spacing: -.03em; }
  p { margin: 10px 0 0; font-size: clamp(17px, 1.65vw, 24px); min-height: 1.6em; }
  @media (prefers-reduced-motion: no-preference) {
    .valley.ready { animation: resolve 680ms ease-out; }
    @keyframes resolve { from { opacity: .3; filter: blur(18px); } }
    p::after { content: "|"; animation: blink 1s steps(2) 5; }
    @keyframes blink { 50% { opacity: 0; } }
  }
</style>
<img class="valley" alt="" fetchpriority="high" decoding="async" src="/hero-valley.webp" onload="this.classList.add('ready')">
<section>
  <h1>${escape(title)}</h1>
  <p>${escape(subtitle || "记录代码，分享思考。")}</p>
</section>
<script>
  if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
    const line = document.querySelector("p");
    const words = Array.from(line.textContent);
    line.setAttribute("aria-label", line.textContent);
    line.textContent = "";
    const timer = setInterval(() => {
      line.textContent += words.shift();
      if (!words.length) clearInterval(timer);
    }, Math.min(110, 4000 / words.length));
  }
</script>`,
  };
}
