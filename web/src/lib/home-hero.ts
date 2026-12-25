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
    background: linear-gradient(#15375c35, #173a5510 30%, #173a5536 52%, transparent 80%),
      url("/hero-valley.webp") center / cover no-repeat #589cae;
    color: white;
    text-align: center;
    text-shadow: 0 2px 8px #122b4e88;
    overflow-wrap: anywhere;
  }
  section { width: min(88vw, 920px); }
  h1 { font-size: clamp(32px, 3vw, 44px); margin: 0; letter-spacing: -.03em; }
  p { margin: 10px 0 0; font-size: clamp(17px, 1.65vw, 24px); min-height: 1.6em; }
  @media (prefers-reduced-motion: no-preference) {
    p::after { content: "|"; animation: blink 1s steps(2) 5; }
    @keyframes blink { 50% { opacity: 0; } }
  }
</style>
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
