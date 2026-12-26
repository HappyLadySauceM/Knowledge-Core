export const symbols = "01<>{}[]/*+#=:.";

function smooth(value: number) {
  const t = Math.max(0, Math.min(1, value));
  return t * t * (3 - 2 * t);
}

// Sample the same crop as object-fit: cover, including the author's vertical alignment.
// 按照 object-fit: cover 的实际裁切范围取色，保留作者选择的垂直对齐位置。
function sample(image: HTMLImageElement, width: number, height: number) {
  const cols = Math.ceil(width / 6);
  const rows = Math.ceil(height / 8);
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  canvas.width = cols;
  canvas.height = rows;
  const scale = Math.max(
    width / image.naturalWidth,
    height / image.naturalHeight,
  );
  const w = width / scale,
    h = height / scale;
  const align =
    image.style.objectPosition === "top"
      ? 0
      : image.style.objectPosition === "bottom"
        ? 1
        : 0.5;
  ctx.drawImage(
    image,
    (image.naturalWidth - w) / 2,
    (image.naturalHeight - h) * align,
    w,
    h,
    0,
    0,
    cols,
    rows,
  );
  const pixels = ctx.getImageData(0, 0, cols, rows).data;

  // Cache the settled character image so the hold and crossfade need only one draw.
  // 缓存聚拢后的字符图，停留及淡入阶段每帧只绘制一次。
  canvas.width = cols * 6;
  canvas.height = rows * 8;
  ctx.font = "bold 9px monospace";
  ctx.textBaseline = "middle";
  const ramp = ".:;+=*ox#%@";
  for (let i = 0; i < cols * rows; i++) {
    const j = i * 4;
    const brightness =
      (pixels[j] * 0.21 + pixels[j + 1] * 0.72 + pixels[j + 2] * 0.07) / 256;
    ctx.fillStyle = `rgb(${pixels[j]} ${pixels[j + 1]} ${pixels[j + 2]})`;
    ctx.fillText(
      ramp[Math.floor(brightness * ramp.length)],
      (i % cols) * 6,
      Math.floor(i / cols) * 8 + 4,
    );
  }
  return { canvas, pixels, cols, rows, width, height, src: image.src };
}

type Art = NonNullable<ReturnType<typeof sample>>;
function pixel(art: Art, u: number, v: number) {
  return (Math.floor(v * art.rows) * art.cols + Math.floor(u * art.cols)) * 4;
}

export function homeFragments(stage: HTMLElement, hero: HTMLElement) {
  const canvas = document.createElement("canvas");
  canvas.className = "home-fragments";
  canvas.setAttribute("aria-hidden", "true");
  const ctx = canvas.getContext("2d");
  const backdrop = new Image();
  const background = hero
    .querySelector("iframe")
    ?.srcdoc.match(
      /(?:src=["']|url\(["']?)(\/hero-valley\.webp|\/api\/v1\/files\/[\da-f-]{36}\/bytes)["')]/i,
    )?.[1];
  if (background && !matchMedia("(prefers-reduced-motion: reduce)").matches)
    backdrop.src = background;
  const cache = new WeakMap<HTMLImageElement, Art>();
  function artwork(
    image: HTMLImageElement | null,
    width: number,
    height: number,
  ) {
    if (!image?.complete || !image.naturalWidth || !width || !height) return;
    const previous = cache.get(image);
    if (
      previous &&
      previous.width === width &&
      previous.height === height &&
      previous.src === image.src
    )
      return previous;
    const art = sample(image, width, height);
    if (art) cache.set(image, art);
    return art;
  }

  const glyphs = Array.from({ length: 4200 }, () => ({
    u: Math.random(),
    v: Math.random(),
    drift: Math.random() - 0.5,
    depth: Math.random(),
    char: symbols[Math.floor(Math.random() * symbols.length)],
  }));
  const forming = new Map<
    HTMLElement,
    { start: number; waitingSince?: number }
  >();
  let pending: WeakSet<HTMLElement> | undefined;
  let frame = 0;
  function restore(card: HTMLElement) {
    card.removeAttribute("data-forming");
    card.style.removeProperty("opacity");
    card.style.removeProperty("--cover-blur");
    forming.delete(card);
  }
  function clear() {
    cancelAnimationFrame(frame);
    canvas.remove();
    pending = undefined;
    hero.style.removeProperty("translate");
    hero.style.removeProperty("mask-image");
    for (const card of forming.keys()) restore(card);
  }

  function switchArticles() {
    for (const card of forming.keys()) restore(card);
    pending = new WeakSet(
      stage.querySelectorAll<HTMLElement>(".issues > .issue"),
    );
    paint(1, true, 0);
  }

  function paint(progress: number, fromFeed: boolean, burst: number) {
    if (!ctx) return;
    cancelAnimationFrame(frame);
    const now = performance.now();
    const width = stage.clientWidth;
    const height = innerHeight;
    const stageTop = stage.getBoundingClientRect().top;
    const heroHeight = hero.offsetHeight;
    const edge = heroHeight * (1 - progress);
    const flow = fromFeed
      ? 0
      : smooth(progress / 0.32) * smooth((1 - progress) / 0.35);
    if (!burst) hero.style.removeProperty("translate");
    const elements = stage.querySelectorAll<HTMLElement>(
      ".mosaic > *, .issues > .issue",
    );
    pending ??= new WeakSet(elements);
    const cards = Array.from(elements, (card, index) => ({
      card,
      index,
      article: card.classList.contains("issue"),
      rect: card.getBoundingClientRect(),
    }))
      .filter(
        ({ rect, article }) =>
          rect.top < height + (article ? (fromFeed ? 0 : edge) : 180) &&
          rect.bottom > 0,
      )
      .map((item) => ({
        ...item,
        image: item.card.querySelector<HTMLImageElement>(".cover-layer img"),
        box: item.card.querySelector(".cover-layer")?.getBoundingClientRect(),
      }));
    for (const card of forming.keys()) {
      if (!cards.some((entry) => entry.card === card)) {
        pending.delete(card);
        restore(card);
      }
    }
    // Stagger newly visible cards once per list, keeping existing start times on scroll.
    // 每批新进入视口的卡片依次启动，滚动时保留已启动卡片的时间。
    let nextStart = now;
    let animate = false;
    const active = [];
    for (const item of cards) {
      const { card, index, rect, image, box } = item;
      if (card.matches(":focus-within")) {
        restore(card);
        pending.delete(card);
        continue;
      }
      if (!burst && !pending.has(card)) {
        if (forming.has(card)) restore(card);
        continue;
      }
      if (!burst && fromFeed && progress < 1 && !forming.has(card)) continue;
      const art = box && artwork(image, box.width, box.height);
      if (item.article && !forming.has(card) && !burst) {
        if (rect.top >= height) continue;
        forming.set(card, { start: nextStart });
        nextStart += 160;
      }
      const state = forming.get(card) ?? { start: now + (index % 2) * 95 };
      forming.set(card, state);
      const elapsed = Math.max(0, now - state.start);
      const duration = box ? 1950 : 950;
      // Keep gathering while a lazy cover decodes, then give it the full character-only hold.
      // 懒加载封面解码期间保持聚拢状态，解码完成后再完整展示纯字符图。
      if (box && !art && elapsed > 540) state.waitingSince ??= now;
      const waiting =
        !art && state.waitingSince && now - state.waitingSince < 1400;
      if (waiting) state.start = now - 540;
      const limit =
        !item.article && progress < 1 && !fromFeed
          ? Math.max(
              smooth((height - rect.top + 180) / 530),
              smooth((progress - 0.68) / 0.32),
            )
          : 1;
      const phase = burst
        ? 1 - burst
        : Math.min(limit, (waiting ? 540 : elapsed) / duration);
      if (phase >= 1) {
        restore(card);
        pending.delete(card);
        continue;
      }
      if (!burst && phase < limit) animate = true;
      const reveal = smooth(
        (phase - (art ? 0.67 : 0.35)) / (art ? 0.33 : 0.65),
      );
      card.toggleAttribute("data-forming", true);
      card.style.opacity = String(reveal);
      if (art)
        card.style.setProperty("--cover-blur", `blur(${(1 - reveal) * 10}px)`);
      if (phase > 0) active.push({ ...item, art, reveal, phase });
    }
    if (animate)
      frame = requestAnimationFrame(() => paint(progress, fromFeed, burst));
    if (!flow && !burst && !active.length) {
      canvas.remove();
      hero.style.removeProperty("mask-image");
      return;
    }

    const source = artwork(backdrop, width, heroHeight);
    // Let native scrolling carry the last painted frame with the covers between redraws.
    // 两次重绘之间，让浏览器带着上一帧粒子和封面一起滚动。
    canvas.style.top = `${-stageTop}px`;
    canvas.style.height = `${height}px`;
    if (!canvas.isConnected) stage.append(canvas);
    const scale = Math.min(devicePixelRatio, 1.5);
    if (
      canvas.width !== Math.round(width * scale) ||
      canvas.height !== Math.round(height * scale)
    ) {
      canvas.width = Math.round(width * scale);
      canvas.height = Math.round(height * scale);
    }
    ctx.setTransform(scale, 0, 0, scale, 0, 0);
    ctx.clearRect(0, 0, width, height);
    ctx.font = "bold 10px monospace";
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    const fade = Math.max(flow, burst) * Math.min(240, height * 0.3);
    if (fade)
      hero.style.maskImage = `linear-gradient(black calc(100% - ${fade}px), transparent)`;
    else hero.style.removeProperty("mask-image");

    if (burst) {
      const veil = smooth((0.86 - progress) / 0.36) * smooth(progress / 0.17);
      // Align the live hero with its character grid before the image becomes visible.
      // 在原图显现之前将大屏与字符网格对齐。
      hero.style.translate = `0 ${(heroHeight - edge) * smooth((0.5 - progress) / 0.23)}px`;
      ctx.globalAlpha = veil;
      ctx.fillStyle = "#09192a";
      ctx.fillRect(0, 0, width, height);
      const settle = smooth((0.59 - progress) / 0.3);
      if (source) {
        ctx.globalAlpha = veil * settle;
        ctx.drawImage(source.canvas, 0, 0, width, heroHeight);
      }
      if (settle === 1 && source) {
        ctx.globalAlpha = 1;
        return;
      }
      for (const { u, v, depth, drift, char } of glyphs) {
        const angle = Math.atan2(v - 0.5, u - 0.5) + drift * burst * 2.6;
        const radius =
          burst * depth * Math.min(width, height) * 0.45 * (1 - settle);
        const x = u * width + Math.cos(angle) * radius;
        const y = v * height + Math.sin(angle) * radius;
        const j = source && pixel(source, u, v);
        ctx.globalAlpha = veil * (1 - settle);
        ctx.fillStyle =
          source && j !== undefined
            ? `rgb(${source.pixels[j]} ${source.pixels[j + 1]} ${source.pixels[j + 2]})`
            : "#bdefff";
        ctx.fillText(char, x, y);
      }
      ctx.globalAlpha = 1;
      return;
    }

    for (const { index, article, rect, box, art, reveal, phase } of active) {
      const target = box ?? rect;
      const gather = smooth(phase / 0.47);
      const solid = smooth((phase - 0.37) / 0.12);
      const alpha =
        (1 - reveal) * (article ? 1 : smooth((height - rect.top + 180) / 130));
      const travel = article ? 0 : flow;
      if (art) {
        ctx.globalAlpha = alpha * smooth(phase / 0.41);
        ctx.fillStyle = "#09192a";
        ctx.beginPath();
        ctx.roundRect(target.left, target.top, target.width, target.height, 14);
        ctx.fill();
        ctx.globalAlpha = alpha * solid;
        ctx.drawImage(
          art.canvas,
          target.left,
          target.top,
          target.width,
          target.height,
        );
      }
      if (solid === 1 && art) continue;
      const columns = art?.cols ?? Math.max(1, Math.floor(target.width / 12));
      const rows = art?.rows ?? Math.ceil(target.height / 14);
      const count = columns * rows;
      const moving = Math.min(count, 1500);
      for (let n = 0; n < moving; n++) {
        const i = Math.floor((n * count) / moving);
        const { u, v, depth, drift, char } =
          glyphs[(i + index * 761) % glyphs.length];
        const t = smooth((gather - depth * 0.24) / 0.76);
        const tx = ((i % columns) + 0.5) / columns,
          ty = (Math.floor(i / columns) + 0.5) / rows;
        const originY = 0.72 + v * 0.28;
        const x0 = u * width;
        const y0 = edge + (originY - 1) * heroHeight;
        const x1 = target.left + tx * target.width;
        const y1 = target.top + ty * target.height;
        const swirl = Math.sin(t * Math.PI);
        const x =
          x1 +
          ((x0 - x1) * travel + drift * 220 * (1 - travel)) * (1 - t) +
          swirl * drift * 180;
        const y =
          y1 +
          ((y0 - y1) * travel - depth * 210 * (1 - travel)) * (1 - t) +
          swirl * Math.sin(u * 9 + depth) * 65;
        if (y < 0 || y > height) continue;
        const a = source && pixel(source, u, originY);
        const b = art && pixel(art, tx, ty);
        const channel = (c: number) => {
          const first = source && a !== undefined ? source.pixels[a + c] : 200;
          const last = art && b !== undefined ? art.pixels[b + c] : first;
          return Math.round(first + (last - first) * t);
        };
        ctx.globalAlpha = alpha * (art ? 1 - solid : 1) * (0.58 + depth * 0.42);
        ctx.fillStyle = `rgb(${channel(0)} ${channel(1)} ${channel(2)})`;
        ctx.fillText(char, x, y);
      }
    }
    ctx.globalAlpha = 1;
  }
  return { paint, clear, switchArticles };
}
