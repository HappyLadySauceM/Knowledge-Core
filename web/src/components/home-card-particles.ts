export const symbols = "01<>{}[]/*+#=:.";

export function scatter() {
  return {
    dx: (Math.random() - 0.5) * 162,
    dy: Math.random() ** 2 * 122 - 22,
    delay: Math.random() * 0.12,
    glyph: symbols[Math.floor(Math.random() * symbols.length)],
  };
}

// Sample ink at the browser's actual character positions, including wrapped lines.
// 按浏览器实际排出的字符位置采样笔画，保留标题的换行。
function strokes(
  heading: HTMLElement,
  card: DOMRect,
  box: DOMRect,
  font: string,
) {
  const nodes = Array.from(heading.childNodes).filter(
    (item) => item.nodeType === Node.TEXT_NODE && item.textContent?.trim(),
  );
  if (!nodes.length) return;
  const mask = document.createElement("canvas");
  mask.width = Math.ceil(box.width);
  mask.height = Math.ceil(box.height);
  const ink = mask.getContext("2d", { willReadFrequently: true });
  if (!ink || !mask.width || !mask.height) return;
  ink.font = font;
  ink.textAlign = "center";
  ink.textBaseline = "middle";
  const range = document.createRange();
  let extent = 1;
  for (const node of nodes) {
    let offset = 0;
    for (const char of node.textContent ?? "") {
      range.setStart(node, offset);
      offset += char.length;
      range.setEnd(node, offset);
      const rect = range.getBoundingClientRect();
      ink.fillText(
        char,
        rect.x + rect.width / 2 - box.x,
        rect.y + rect.height / 2 - box.y,
      );
    }
    range.selectNodeContents(node);
    extent = Math.max(extent, range.getBoundingClientRect().right - box.x);
  }
  const { width, height } = mask;
  const pixels = ink.getImageData(0, 0, width, height).data;
  const points = [];
  const step = Math.max(2, Math.ceil(Math.sqrt((width * height) / 3600)));
  for (let y = 0; y < height; y += step) {
    for (let x = 0; x < width; x += step) {
      if (pixels[(y * width + x) * 4 + 3] < 80) continue;
      points.push({
        x: box.x - card.x + x,
        y: box.y - card.y + y,
        column: Math.min(1, x / extent),
        ...scatter(),
      });
    }
  }
  return points.length
    ? {
        points,
        heading,
        remaining: Math.max(0, width - extent),
      }
    : undefined;
}

// Cache the ink, not the animation clock or canvas. Scroll positions are relative to the card.
// 仅缓存笔画，按卡片内的相对位置复用，动画时钟和画布每次重新创建。
const inkCache = new WeakMap<
  HTMLElement,
  { key: string; ink: NonNullable<ReturnType<typeof strokes>> }
>();

export function cardTitles(card: HTMLElement, box: DOMRect) {
  const selector = card.matches(".site-counts > div")
    ? "dt, dd"
    : card.matches(".rail-item > section")
      ? ":scope > h2, :scope > h3"
      : "h1, h2, h3";
  return Array.from(card.querySelectorAll<HTMLElement>(selector), (heading) => {
    const rect = heading.getBoundingClientRect();
    const style = getComputedStyle(heading);
    const font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    const key = [
      rect.x - box.x,
      rect.y - box.y,
      rect.width,
      rect.height,
      font,
      style.letterSpacing,
      style.lineHeight,
      style.textAlign,
      heading.textContent,
    ].join("|");
    const saved = inkCache.get(heading);
    const ink =
      saved?.key === key ? saved.ink : strokes(heading, box, rect, font);
    if (!ink) return;
    if (saved?.ink !== ink && document.fonts.status === "loaded")
      inkCache.set(heading, { key, ink });
    return { ...ink, color: style.color };
  }).filter((title) => title !== undefined);
}

export function cardParticles(card: HTMLElement) {
  const box = card.getBoundingClientRect();
  const statRow = card.matches(".site-counts > div");
  const titles = cardTitles(card, box);
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(box.width);
  const padding = statRow ? 16 : 0;
  canvas.height = Math.round(box.height) + padding * 2;
  canvas.setAttribute("aria-hidden", "true");
  canvas.style.cssText = `position:absolute;top:${-padding}px;left:0;width:100%;height:calc(100% + ${padding * 2}px);pointer-events:none;z-index:2`;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const { width, height } = canvas;
  const color = titles[0]?.color ?? getComputedStyle(card).color;
  const travel = Math.min(1, height / 270);
  const edges: (ReturnType<typeof scatter> & { x: number; y: number })[] = [];
  if (!statRow) {
    for (let x = 10; x < width - 8; x += 15) {
      edges.push({ x, y: 4, ...scatter() }, { x, y: height - 4, ...scatter() });
    }
    for (let y = 10; y < height - 8; y += 15) {
      edges.push({ x: 4, y, ...scatter() }, { x: width - 4, y, ...scatter() });
    }
  }

  // Draw each symbol once. All cards follow their own entrance clock, even during scrolling.
  // 符号只栅格化一次，滚动时仍跟随各自卡片的入场进度。
  const atlas = document.createElement("canvas");
  atlas.width = 12 * symbols.length;
  atlas.height = 14;
  const brush = atlas.getContext("2d");
  if (!brush) return;
  brush.fillStyle = ctx.fillStyle = color;
  brush.textBaseline = "middle";
  brush.textAlign = "center";
  brush.font = "bold 11px monospace";
  for (let i = 0; i < symbols.length; i++)
    brush.fillText(symbols[i], i * 12 + 6, 7);

  const fly = (point: (typeof edges)[number], p: number, size: number) => {
    const arc = Math.sin(Math.PI * p);
    const move = p * p * (3 - 2 * p);
    const x = point.x + point.dx * arc;
    const y = padding + point.y + (point.dy * arc + (1 - move) * 32) * travel;
    if (size <= 2) ctx.fillRect(x - 1, y - 1, 2, 2);
    else
      ctx.drawImage(
        atlas,
        symbols.indexOf(point.glyph) * 12,
        0,
        12,
        14,
        x - size / 2,
        y - size / 2,
        size,
        size,
      );
  };
  return (clock: Animation, delay: number, duration: number) => {
    card.append(canvas);
    const start = 0.63;
    const sweep = 0.31;
    const reveals = titles.map((title) =>
      title.heading.animate(
        [
          { clipPath: "inset(0 100% 0 0)" },
          {
            clipPath: `inset(0 ${title.remaining}px 0 0)`,
            offset: sweep / (1 - start),
          },
          { clipPath: "inset(0 0% 0 0)" },
        ],
        {
          delay: delay + duration * start - Number(clock.currentTime),
          duration: duration * (1 - start),
          fill: "backwards",
        },
      ),
    );
    let frame = 0;
    const paint = () => {
      const t = (Number(clock.currentTime) - delay) / duration;
      if (t >= (titles.length ? start + sweep : 0.66)) {
        canvas.remove();
        return;
      }
      frame = requestAnimationFrame(paint);
      if (t <= 0) return;
      ctx.clearRect(0, 0, width, height);
      if (t < 0.66)
        for (const point of edges) {
          const p = (t - point.delay) / 0.54;
          if (p <= 0 || p >= 1) continue;
          ctx.globalAlpha = Math.sin(Math.PI * p) * 0.55;
          fly(point, p, 12 - 10 * p);
        }
      for (const title of titles) {
        for (const point of title.points) {
          // Each particle stays on its stroke until the native text reaches this column.
          // 粒子在笔画上停留，直到原生标题显现到这一列。
          const landing = start + sweep * point.column;
          const from = 0.12 + point.delay + point.column * 0.16;
          if (t < from || t >= landing) continue;
          const settled = landing - 0.13 - point.delay * 0.5;
          const p = Math.min(1, (t - from) / (settled - from));
          ctx.globalAlpha = Math.min(0.94, p * 1.6);
          fly(point, p, 2 + 10 * (1 - p * p));
        }
      }
    };
    frame = requestAnimationFrame(paint);
    return () => {
      cancelAnimationFrame(frame);
      for (const reveal of reveals) reveal.cancel();
      canvas.remove();
    };
  };
}
