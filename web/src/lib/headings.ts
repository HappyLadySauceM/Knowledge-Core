import { fromMarkdown } from "mdast-util-from-markdown";
import { toString } from "mdast-util-to-string";
export const headingID = (text: string) =>
  "section-" +
  (text
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .trim()
    .replace(/\s+/g, "-") || "heading");
export type Reference = {
  from: number;
  to: number;
  url: string;
  label: string;
  image: boolean;
  wiki: boolean;
};
export function inspectNote(source: string) {
  const tree = fromMarkdown(source),
    seen = new Map<string, number>(),
    ids = new Set<string>();
  const outline: {
      text: string;
      level: number;
      id: string;
      from: number;
      line: number;
    }[] = [],
    refs: Reference[] = [],
    tags = new Set<string>();
  function walk(n: (typeof tree.children)[number]) {
    const from = n.position?.start.offset ?? 0,
      to = n.position?.end.offset ?? 0;
    if (n.type === "heading") {
      const text = toString(n),
        base = headingID(text),
        count = (seen.get(base) || 0) + 1;
      seen.set(base, count);
      let id = count === 1 ? base : base + "-" + count;
      while (ids.has(id)) id += "-2";
      ids.add(id);
      outline.push({
        text,
        id,
        level: n.depth,
        from,
        line: n.position?.start.line || 1,
      });
    }
    if (n.type === "image" || n.type === "link" || n.type === "definition") {
      refs.push({
        from,
        to,
        url: n.url,
        label: n.type === "image" ? n.alt || "" : toString(n),
        image: n.type === "image",
        wiki: false,
      });
      return;
    }
    if (n.type === "text") {
      const part = source.slice(from, to);
      for (const m of part.matchAll(
        /(!?)\[\[([^\]\n|]+)(?:\|([^\]\n]*))?\]\]/g,
      )) {
        const start = from + m.index;
        refs.push({
          from: start,
          to: start + m[0].length,
          url: m[2],
          label: m[3] || m[2],
          image: !!m[1],
          wiki: true,
        });
      }
      for (const t of part.matchAll(/(?:^|\s)#([\p{L}\p{N}_/-]+)/gu))
        tags.add(t[1]);
    }
    if ("children" in n)
      for (const child of n.children) walk(child as typeof n);
  }
  for (const n of tree.children) walk(n);
  return { outline, refs, tags: [...tags] };
}
export function headings(source: string) {
  return inspectNote(source).outline;
}
export function replaceRefs(
  source: string,
  refs: Reference[],
  replace: (r: Reference) => string | undefined,
) {
  let result = "",
    pos = 0;
  for (const r of refs) {
    const value = replace(r);
    if (value === undefined) continue;
    result += source.slice(pos, r.from) + value;
    pos = r.to;
  }
  return result + source.slice(pos);
}
export function resourceLink(r: Reference, url: string) {
  const width = r.image && /^\d+$/.test(r.label) ? r.label : "";
  const label = (width ? r.url.split("/").pop() || "图片" : r.label).replace(
    /[[\]\\]/g,
    "",
  );
  return (
    (r.image ? "!" : "") +
    "[" +
    label +
    (width ? "|" + width : "") +
    "](" +
    url.replaceAll(" ", "%20").replaceAll(")", "%29").replaceAll("(", "%28") +
    ")"
  );
}
export function wikiTarget(
  url: string,
  posts: { title: string; slug: string }[],
) {
  const [name, section] = url.split("#"),
    key = name.replace(/\.md$/i, "");
  const matches = posts.filter((p) => p.slug === key || p.title === key);
  if (key && matches.length !== 1) return;
  return (
    (key ? "/posts/" + matches[0].slug : "") +
    (section ? "#" + headingID(section) : "")
  );
}
export function colorFor(slug: string, color?: string) {
  return (
    color ||
    ["#3867d6", "#c45320", "#018677", "#8753c5", "#c43e72", "#22769b"][
      Array.from(slug).reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 0) % 6
    ]
  );
}

// Store palette names in inert Markdown comments so other readers can ignore them.
// 用 Markdown 注释存储调色板名称，其他阅读器可忽略。
export function blockColors(raw: string) {
  const values = raw.match(/^<!--kc-color:([a-z:,]+)-->$/)?.[1].split(",");
  if (
    !values?.every((pair) =>
      /^(default|gray|brown|red|orange|yellow|green|blue|purple|pink):(default|gray|brown|red|orange|yellow|green|blue|purple|pink)$/.test(
        pair,
      ),
    )
  )
    return;
  return values.map((pair) => pair.split(":"));
}

// BlockNote separates paragraphs with two line endings, even for empty blocks.
// 块编辑每两个换行分隔一段，开头和末尾无需预留段间分隔。
export function emptyParagraphs(
  lines: number,
  leading: boolean,
  trailing = false,
) {
  const extra = lines - (leading || trailing ? 0 : 2);
  return Math.max(0, trailing ? Math.floor(extra / 2) : Math.ceil(extra / 2));
}
