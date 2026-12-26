import { particleRenderer } from "./home-particles";
import {
  cardParticles,
  cardTitles,
  scatter,
  symbols,
} from "./home-card-particles";

function smooth(value: number) {
  const t = Math.max(0, Math.min(1, value));
  return t * t * (3 - 2 * t);
}

// Sample the same crop as object-fit: cover, including the author's vertical alignment.
// 按照 object-fit: cover 的实际裁切范围取色，保留作者选择的垂直对齐位置。
function sample(image: HTMLImageElement, width: number, height: number) {
  const step = Math.max(
    image.closest(".cover-layer") ? 1.3 : 1,
    Math.sqrt((width * height) / (48 * 24000)),
  );
  const cols = Math.ceil(width / (6 * step));
  const rows = Math.ceil(height / (8 * step));
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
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
  ctx.scale(6 / ctx.measureText("0").width, 1);
  const rgb = [0, 0, 0];
  let weight = 0;
  for (let row = 0; row < rows; row++) {
    let line = "";
    for (let col = 0; col < cols; col++) {
      const j = (row * cols + col) * 4;
      const alpha = pixels[j + 3];
      weight += alpha;
      rgb[0] += pixels[j] * alpha;
      rgb[1] += pixels[j + 1] * alpha;
      rgb[2] += pixels[j + 2] * alpha;
      const brightness =
        (pixels[j] * 0.21 + pixels[j + 1] * 0.72 + pixels[j + 2] * 0.07) / 256;
      line += ramp[Math.floor(brightness * ramp.length)];
    }
    ctx.fillText(line, 0, row * 8 + 4);
  }
  if (!weight) return;
  // Tint all rows in one pass instead of issuing a draw per character.
  // 整张字符图一次着色，避免逐个字符调用绘制。
  ctx.resetTransform();
  ctx.globalCompositeOperation = "source-in";
  ctx.drawImage(
    image,
    (image.naturalWidth - w) / 2,
    (image.naturalHeight - h) * align,
    w,
    h,
    0,
    0,
    canvas.width,
    canvas.height,
  );
  const tint = rgb.map((sum) => Math.round(sum / weight));
  return {
    canvas,
    cols,
    rows,
    width,
    height,
    src: image.currentSrc || image.src,
    position: image.style.objectPosition,
    tint,
  };
}

type Art = NonNullable<ReturnType<typeof sample>>;
const railCard = ".rail-item > section";
const railItems = `${railCard}, .site-counts > div`;
const feedItems = `.issues > .issue, ${railItems}`;
const transitionItems = `.announcement, .mosaic > *, ${feedItems}, .category-tabs`;

function sceneScale(width: number) {
  return Math.min(devicePixelRatio, 1.5, 2048 / width);
}

export function homeFragments(stage: HTMLElement, hero: HTMLElement) {
  let gpu: ReturnType<typeof particleRenderer>;
  let surface: HTMLCanvasElement | undefined;
  let warmup = 0;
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
      previous.src === (image.currentSrc || image.src) &&
      previous.position === image.style.objectPosition
    )
      return previous;
    const art = sample(image, width, height);
    if (art) cache.set(image, art);
    return art;
  }

  backdrop.onload = () => {
    if (!stage.isConnected) return;
    artwork(backdrop, stage.clientWidth, innerHeight);
    warmup = requestAnimationFrame(() => {
      const width = stage.clientWidth;
      const scale = sceneScale(width);
      gpu = particleRenderer(width * scale, innerHeight * scale);
    });
  };

  const glyphs = Array.from({ length: 4200 }, () => ({
    u: Math.random(),
    v: Math.random(),
    drift: Math.random() - 0.5,
    depth: Math.random(),
    char: symbols[Math.floor(Math.random() * symbols.length)],
  }));
  const cards = new Map<HTMLElement, { frame?: number }>();
  const entrances = new Map<HTMLElement, () => void>();
  // A Hero turn starts a new sidebar entrance. Article pagination keeps the same sidebar.
  // 每次从大屏进入正文时侧栏重新入场，文章分页则复用当前侧栏。
  let shownRail = new WeakSet<HTMLElement>();
  const rowVisibility = 0.85;
  function belowFold(card: HTMLElement, rect: DOMRect) {
    const threshold = card.matches(".site-counts > div")
      ? rect.height * rowVisibility
      : 0;
    return !rect.width || rect.top + threshold >= innerHeight;
  }

  function visibleCard(card: HTMLElement) {
    const box = card.matches(".issue, .features")
      ? card.querySelector(".cover-layer")
      : card.querySelector(".rail-image");
    const rect = (box ?? card).getBoundingClientRect();
    if (belowFold(card, rect) || rect.bottom <= 0) return;
    const art = artwork(
      box?.querySelector("img") ?? null,
      rect.width,
      rect.height,
    );
    return { rect, art, card };
  }

  function visibleTargets() {
    return Array.from(
      stage.querySelectorAll<HTMLElement>(transitionItems),
      visibleCard,
    )
      .filter((item) => item !== undefined)
      .sort((a, b) => a.rect.top - b.rect.top || a.rect.left - b.rect.left);
  }

  // Sample one visible card per idle callback while the Hero covers the feed.
  // 大屏遮住正文时，每次空闲只预采样一张首屏卡片。
  let prepared: ReturnType<typeof prepareScene> | undefined;
  let preview = 0;
  function prewarm() {
    const items = stage.querySelectorAll<HTMLElement>(transitionItems);
    let index = 0;
    const next = () => {
      if (index === items.length) {
        preview = 0;
        if (gpu && backdrop.naturalWidth)
          prepared = prepareScene(visibleTargets());
        return;
      }
      const card = items[index++];
      if (card?.isConnected && visibleCard(card))
        cardTitles(card, card.getBoundingClientRect());
      schedule();
    };
    function schedule() {
      preview =
        typeof window.requestIdleCallback === "function"
          ? requestIdleCallback(next)
          : requestAnimationFrame(next);
    }
    if (items.length) schedule();
  }

  let lastEntrance = -1;
  const observer = new IntersectionObserver(
    (entries) => {
      const incoming = entries.filter(
        ({ target, isIntersecting, intersectionRatio }) => {
          const card = target as HTMLElement;
          if (!cards.has(card)) return false;
          if (!isIntersecting) {
            if (card.hasAttribute("data-forming")) restore(card);
            return false;
          }
          // The panel border can enter the viewport well before any of its numbers.
          // 统计卡边框可能先于数值进入视口，等每行基本可见后再逐行聚合。
          return (
            !card.hasAttribute("data-forming") &&
            (!card.matches(".site-counts > div") ||
              intersectionRatio >= rowVisibility)
          );
        },
      );
      incoming.sort(
        (a, b) =>
          a.boundingClientRect.top - b.boundingClientRect.top ||
          a.boundingClientRect.left - b.boundingClientRect.left,
      );
      // Distribute the whole batch across the delay window instead of clamping its tail.
      // 将同批卡片均匀错开，避免末尾多张卡片同时达到延迟上限。
      const interval = Math.min(160, 640 / Math.max(1, incoming.length - 1));
      const batch = performance.now();
      incoming.forEach(({ target }, index) => {
        const card = target as HTMLElement;
        const state = cards.get(card)!;
        card.removeAttribute("data-queued");
        card.setAttribute("data-forming", "");
        const start = batch + interval * index;
        const prepare = async (now: number) => {
          if (now < start) {
            state.frame = requestAnimationFrame(prepare);
            return;
          }
          // Only sample a direct cover, never a thumbnail nested in the sidebar.
          // 只采样卡片自身的封面，避免将侧栏内的缩略图当作区块封面。
          const layer = card.querySelector<HTMLElement>(
            ":scope > .cover > .cover-layer, .rail-image",
          );
          const image = layer?.querySelector("img");
          if (layer && !image?.complete && now - start < 1200) {
            state.frame = requestAnimationFrame(prepare);
            return;
          }
          state.frame = undefined;
          if (image?.complete && image.naturalWidth) {
            try {
              await image.decode();
            } catch {
              if (cards.get(card) === state) restore(card);
              return;
            }
            if (cards.get(card) !== state) return;
          }
          // Decodes can finish together even when they started on different frames.
          // 即使错开了解码起点，也可能同帧完成，每帧只启动一张卡片。
          const launch = (time: number) => {
            if (time === lastEntrance) {
              state.frame = requestAnimationFrame(launch);
              return;
            }
            lastEntrance = time;
            state.frame = undefined;
            const box = layer?.getBoundingClientRect();
            const art = box && artwork(image ?? null, box.width, box.height);
            card.style.removeProperty("opacity");
            enterCard(card, art, 0);
          };
          state.frame = requestAnimationFrame(launch);
        };
        state.frame = requestAnimationFrame(prepare);
      });
    },
    { threshold: [0, rowVisibility] },
  );

  function restore(card: HTMLElement) {
    entrances.get(card)?.();
    entrances.delete(card);
    const state = cards.get(card);
    if (!state) return;
    observer.unobserve(card);
    if (state.frame) cancelAnimationFrame(state.frame);
    card.style.removeProperty("opacity");
    card.removeAttribute("data-queued");
    card.removeAttribute("data-forming");
    cards.delete(card);
  }

  function clear(keepEntrances = false) {
    if (preview) {
      if (typeof window.cancelIdleCallback === "function")
        cancelIdleCallback(preview);
      else cancelAnimationFrame(preview);
      preview = 0;
    }
    if (surface || prepared) {
      prepared = undefined;
      surface?.remove();
      gpu?.release();
      surface = undefined;
    }
    hero.style.removeProperty("opacity");
    if (!keepEntrances) {
      for (const cancel of entrances.values()) cancel();
      entrances.clear();
    }

    for (const card of cards.keys()) restore(card);
  }

  function dispose() {
    clear();
    backdrop.onload = null;
    cancelAnimationFrame(warmup);
    gpu?.dispose();
    observer.disconnect();
  }

  // Hide pending cards before the first scroll frame, including through a fast fling.
  // 首次滚动前隐藏待入场卡片，快速滑动也不会先闪出原图和说明。
  function enterFeed(newList = false) {
    if (newList) clear();
    const items = Array.from(stage.querySelectorAll<HTMLElement>(feedItems));
    const pending = items.filter((card) => {
      if (entrances.has(card) || shownRail.has(card)) return false;
      if (newList) return true;
      if (belowFold(card, card.getBoundingClientRect())) return true;
      if (card.matches(railItems)) shownRail.add(card);
      return false;
    });
    for (const card of pending) {
      if (card.matches(":focus-within")) continue;
      card.style.opacity = "0";
      cards.set(card, {});
      card.setAttribute("data-queued", "");
      observer.observe(card);
    }
  }

  function focus(event: FocusEvent) {
    const card =
      event.target instanceof Element &&
      event.target.closest<HTMLElement>(`.issue, ${railCard}`);
    if (card) restore(card);
  }

  function enterCard(
    card: HTMLElement,
    art: Art | undefined,
    delay: number,
    pending?: (() => void)[],
  ) {
    if (card.matches(railItems)) shownRail.add(card);
    const gatherTime = 860;
    const fadeTime = 440;
    const statRow = card.matches(".site-counts > div");
    const duration = art ? gatherTime + fadeTime : statRow ? 1200 : 920;
    const animations: Animation[] = [];
    const entrance = card.animate(
      [
        {
          opacity: 0,
          translate:
            statRow || card.querySelector(".site-counts") ? "0 0" : "0 12px",
          visibility: "hidden",
        },
        {
          opacity: 1,
          translate: "0 0",
          visibility: "visible",
          offset: 0.5,
        },
      ],
      { delay, duration, fill: "backwards", easing: "ease-in-out" },
    );
    animations.push(entrance);
    const cover =
      card.querySelector<HTMLElement>(":scope > .cover, .rail-image") ?? card;
    let overlay: HTMLElement | undefined;
    let stopParticles: (() => void) | undefined;
    const attach = () => {
      if (entrances.get(card) !== cancel) return;
      const particles = cardParticles(card);
      const remaining = delay - Number(entrance.currentTime);
      const crossfade = {
        delay: remaining + gatherTime,
        duration: fadeTime,
        fill: "both",
        easing: "ease-in-out",
      } satisfies KeyframeAnimationOptions;
      overlay = art && gather(cover, art, remaining, animations);
      if (overlay) {
        animations.push(
          overlay.animate([{ opacity: 1 }, { opacity: 0 }], crossfade),
        );
        const content = card.querySelectorAll(
          ":scope > .cover > .cover-layer, :scope > .cover + div > :not(h2), :scope > a > .cover-layer, :scope > a > div > span, :scope > .dots, .rail-image > img",
        );
        for (const item of content) {
          animations.push(
            item.animate([{ opacity: 0 }, { opacity: 1 }], crossfade),
          );
        }
      }
      stopParticles = particles?.(entrance, delay, duration);
    };
    const cancel = () => {
      for (const animation of animations) animation.cancel();
      stopParticles?.();
      if (overlay) {
        overlay.replaceChildren();
        overlay.remove();
        cover.style.removeProperty("background");
      }
    };
    entrances.set(card, cancel);
    if (pending) pending.push(attach);
    else attach();
    entrance.onfinish = () => {
      if (entrances.get(card) === cancel) restore(card);
    };
  }

  function prepareScene(targets: ReturnType<typeof visibleTargets>) {
    const width = stage.clientWidth;
    const height = innerHeight;
    const source = artwork(backdrop, width, height);
    const scale = sceneScale(width);
    const radius = Math.min(width, height);
    // Reuse the colored character grid instead of laying out thousands of strings per frame.
    // 复用已着色的字符网格，避免每帧排版数千个字符。
    function glyph(art: Art | undefined, u: number, v: number) {
      if (!art) return;
      return {
        canvas: art.canvas,
        x: Math.floor(u * art.cols) * 6,
        y: Math.floor(v * art.rows) * 8,
      };
    }
    const points = glyphs
      .slice(0, Math.min(glyphs.length, Math.ceil((width * height) / 180)))
      .map(({ u, v, depth, drift, char }, i) => {
        const angle = Math.atan2(v - 0.5, u - 0.5) + drift * 1.4;
        const target = targets.length ? targets[i % targets.length] : undefined;
        const rect = target?.rect;
        const art = target?.art;
        const ink = glyph(source, u, v);
        return {
          x: u * width,
          y: v * height,
          tx: rect ? rect.left + rect.width * u : u * width,
          ty: rect ? rect.top + rect.height * v : v * height,
          dx: Math.cos(angle) * radius * (0.12 + depth * 0.27),
          dy: (Math.sin(angle) * 0.22 - 0.29) * radius * (0.35 + depth),
          delay: (1 - v) * 0.2 + depth * 0.06,
          depth,
          char,
          ink,
          end: glyph(art, u, v) ?? ink,
        };
      });

    const accelerated =
      source && gpu?.prepare(width, height, scale, source, targets, points);
    return { width, height, scale, targets, source, points, accelerated };
  }

  function transition(entering: boolean) {
    const cached = prepared;
    prepared = undefined;
    clear();
    if (entering) shownRail = new WeakSet();
    const targets = visibleTargets();
    // Layout, carousel images and viewport scale may change while the Hero is idle.
    // 大屏停留期间可能发生重排、轮播换图或缩放，命中时才复用已上传的轨迹。
    const reusable =
      cached &&
      !cached.accelerated?.contextLost() &&
      cached.width === stage.clientWidth &&
      cached.height === innerHeight &&
      cached.scale === sceneScale(cached.width) &&
      cached.targets.length === targets.length &&
      targets.every(({ card, art, rect }, i) => {
        const old = cached.targets[i];
        return (
          old.card === card &&
          old.art === art &&
          old.rect.x === rect.x &&
          old.rect.y === rect.y &&
          old.rect.width === rect.width &&
          old.rect.height === rect.height
        );
      });
    const { width, height, scale, source, points, accelerated } = reusable
      ? cached
      : prepareScene(targets);
    const canvas = accelerated?.canvas ?? document.createElement("canvas");
    surface = canvas;
    canvas.className = "home-fragments";
    canvas.setAttribute("aria-hidden", "true");
    canvas.style.height = height + "px";
    const ctx = accelerated ? null : canvas.getContext("2d");
    if (ctx) {
      canvas.width = width * scale;
      canvas.height = height * scale;
      ctx.scale(scale, scale);
    }
    stage.append(canvas);
    const pending: (() => void)[] = [];
    if (entering) {
      // Keep a visible beat between cards without holding the scroll lock for the whole sequence.
      // 卡片依次入场，翻页结束即可滚动，无需等到最后一张。
      const interval = Math.min(110, 1320 / Math.max(1, targets.length - 1));
      targets.forEach(({ card, art }, index) => {
        const delay = 670 + index * interval;
        enterCard(card, art, delay, pending);
      });
    }
    let interval = 1000 / 60;
    let budget = points.length;
    let slowFrames = 0;
    let previous = 0;
    let samples = 0;
    // Both directions use the same particle trajectories.
    // 正反向共用同一组粒子轨迹。
    return (t: number, now: number) => {
      // Build one card per frame during the hidden lead-in. Catch up before the first reveal.
      // 复用入场前的隐藏时间，逐帧创建卡片图层，低帧率时在首张显现前补齐。
      if (t > 0 && pending.length) {
        do {
          pending.shift()?.();
        } while (t >= 0.58 && pending.length);
      }
      // Trim a random subset only after repeated missed frames, keeping the same trajectories.
      // 多次掉帧后才减少部分随机粒子，剩余粒子保持原有轨迹。
      const delta = now - previous;
      // Ignore the unsynchronised first frame. Learn faster refresh rates over several frames.
      // 首帧不与刷新周期同步，连续采样后再按较高刷新率调整预算。
      if (
        previous &&
        delta >= 3.5 &&
        delta < interval * 0.9 &&
        ++samples >= 3
      ) {
        interval = Math.max(1000 / 240, delta);
        samples = slowFrames = 0;
      }
      if (previous && delta > interval * 1.6 && ++slowFrames === 3) {
        budget = Math.max(
          Math.ceil(points.length * 0.35),
          Math.floor(budget * 0.75),
        );
        slowFrames = 0;
      }
      previous = now;
      const edge = Math.max(0, (1.28 - t * 3.7) * 100);
      // The canvas already covers the Hero up to the moving edge. Avoid a second full-screen mask.
      // 画布已遮住渐变边缘经过的区域，避免再绘制一层全屏遮罩。
      hero.style.opacity = edge > 0 ? "" : "0";
      const reveal = smooth((t - (entering ? 0.65 : 0.82)) / 0.18);
      canvas.style.opacity = String(1 - reveal);
      if (accelerated) return accelerated.draw(t, budget, !entering);
      if (!ctx) return;
      ctx.clearRect(0, 0, width, height);
      if (edge > 0) {
        const wave = (edge / 100) * height;
        const veil = ctx.createLinearGradient(0, wave - height * 0.28, 0, wave);
        veil.addColorStop(0, "#0c192800");
        veil.addColorStop(1, "#0c1928");
        ctx.fillStyle = veil;
      } else ctx.fillStyle = "#0c1928";
      ctx.fillRect(0, 0, width, height);
      if (t >= 0.82) return;
      if (source && t < 0.56) {
        const bands = 32;
        for (let i = 0; i < bands; i++) {
          const local = t - (1 - i / bands) * 0.26;
          ctx.globalAlpha =
            smooth(local / 0.09) * (1 - smooth((local - 0.08) / 0.22));
          if (!ctx.globalAlpha) continue;
          const h = source.canvas.height / bands;
          ctx.drawImage(
            source.canvas,
            0,
            i * h,
            source.canvas.width,
            h,
            0,
            (i * height) / bands,
            width,
            height / bands,
          );
        }
      }
      ctx.font = "bold 11px monospace";
      ctx.textBaseline = "middle";
      ctx.textAlign = "center";
      const fade = 1 - smooth((t - 0.6) / 0.22);
      ctx.fillStyle = "#a3d9ec";
      for (let i = 0; fade > 0 && i < budget; i++) {
        const p = points[i];
        const local = t - p.delay;
        if (local <= 0) continue;
        const move = smooth((local - 0.12) / 0.47);
        const burst = Math.sin(Math.PI * smooth(local / 0.61));
        ctx.globalAlpha = smooth(local / 0.12) * fade * (0.62 + 0.38 * p.depth);
        const tile = move > p.depth ? p.end : p.ink;
        const x = p.x + (p.tx - p.x) * move + p.dx * burst;
        const y = p.y + (p.ty - p.y) * move + p.dy * burst;
        if (tile)
          ctx.drawImage(
            tile.canvas,
            tile.x,
            tile.y,
            6,
            8,
            x - 4,
            y - 5.5,
            8,
            11,
          );
        else ctx.fillText(p.char, x, y);
      }
      const alpha = entering
        ? 0
        : smooth((t - 0.46) / 0.13) * (1 - smooth((t - 0.6) / 0.07));
      for (const { art, rect } of targets) {
        if (!art || !alpha) continue;
        ctx.globalAlpha = alpha;
        ctx.fillStyle = `rgb(${art.tint.join(" ")} / 45%)`;
        ctx.fillRect(rect.left, rect.top, rect.width, rect.height);
        ctx.drawImage(art.canvas, rect.left, rect.top, rect.width, rect.height);
      }
      ctx.globalAlpha = 1;
    };
  }

  // Rasterize scattered characters once. Only transforms and opacity change during scrolling.
  // 分层字符只绘制一次，滚动期间只改变位移和透明度。
  function gather(
    cover: HTMLElement,
    art: Art,
    delay: number,
    animations: Animation[],
  ) {
    const overlay = document.createElement("div");
    overlay.className = "issue-fragments";
    overlay.setAttribute("aria-hidden", "true");
    const { canvas: settled, cols, rows } = art;
    // Each character belongs to exactly one flight layer, so the paths end in the complete image.
    // 每个字符只进入一个运动图层，所有轨迹的终点刚好拼成完整封面。
    const sheets = Array.from({ length: 6 }, () => {
      const sheet = document.createElement("canvas");
      sheet.width = settled.width;
      sheet.height = settled.height;
      overlay.append(sheet);
      const { dx, dy, delay: lag } = scatter();
      const frames = Array.from({ length: 17 }, (_, i) => {
        const t = i / 16;
        const arc = Math.sin(Math.PI * t);
        const x = dx * arc;
        const y = dy * arc - (1 - smooth(t)) * 85;
        return {
          transform: `translate(${x}px, ${y}px)`,
          opacity: smooth(t / 0.48),
        };
      });
      animations.push(
        sheet.animate(frames, {
          duration: 720,
          delay: delay + lag * 1000,
          fill: "both",
        }),
      );
      return sheet.getContext("2d");
    });
    for (let i = 0; i < rows * cols; i++) {
      const brush = sheets[Math.floor(Math.random() * sheets.length)];
      const x = (i % cols) * 6;
      const y = Math.floor(i / cols) * 8;
      brush?.drawImage(settled, x, y, 6, 8, x, y, 6, 8);
    }
    // Keep all particle layers out of flow even before the animation styles load.
    // 动画样式尚未加载时，画布也不能参与卡片布局。
    const bounds = "position:absolute;inset:0;width:100%;height:100%";
    overlay.style.cssText =
      bounds + ";overflow:hidden;pointer-events:none;background:none";
    for (const sheet of overlay.querySelectorAll("canvas"))
      sheet.style.cssText = bounds;
    cover.style.background = `rgb(${art.tint.join(" ")} / 45%)`;
    cover.prepend(overlay);
    return overlay;
  }
  return { transition, prewarm, enterFeed, focus, clear, dispose };
}
