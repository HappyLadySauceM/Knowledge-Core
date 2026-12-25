"use client";
import { Children, isValidElement, useState, type ReactNode } from "react";
import ReactMarkdown, {
  defaultUrlTransform,
  type Components,
} from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeHighlight from "rehype-highlight";
import { Check, Copy, WrapText, ListOrdered, Maximize2 } from "lucide-react";
import {
  blockColors,
  emptyParagraphs,
  inspectNote,
  replaceRefs,
  resourceLink,
  wikiTarget,
} from "@/lib/headings";
import { Modal } from "./ui/modal";
import { MediaImage } from "@/components/media-image";
export { headingID, headings } from "@/lib/headings";
function textOf(node: ReactNode): string {
  return Children.toArray(node)
    .map((child) =>
      typeof child === "string" || typeof child === "number"
        ? String(child)
        : isValidElement<{ children?: ReactNode }>(child)
          ? textOf(child.props.children)
          : "",
    )
    .join("");
}
export function CopyCode({ read }: { read: () => string }) {
  const [result, set] = useState("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(read());
      set("已复制");
    } catch {
      set("复制失败");
    }
    setTimeout(() => set(""), 2000);
  }
  return (
    <button type="button" aria-label="复制代码" onClick={copy}>
      {result === "已复制" ? <Check /> : <Copy />}
      {result || "复制"}
    </button>
  );
}
function CodeBlock({ children }: { children: ReactNode }) {
  const [wrap, toggle] = useState(false),
    [numbers, count] = useState(true),
    [full, open] = useState(false),
    [long, expand] = useState(false);
  const raw = textOf(children).replace(/\n$/, ""),
    lines = raw.split("\n").length;
  const lang = isValidElement<{ className?: string }>(children)
    ? children.props.className?.match(/language-([\w#+-]+)/)?.[1]
    : "";
  const code = (
    <pre
      tabIndex={0}
      role="region"
      aria-label="代码块"
      className={wrap ? "wrapped" : ""}
    >
      {numbers && !wrap && (
        <span className="numbers" aria-hidden>
          {Array.from({ length: lines }, (_, i) => i + 1).join("\n")}
        </span>
      )}
      {children}
    </pre>
  );
  return (
    <div className={"snippet " + (lines > 16 && !long ? "trim" : "")}>
      <div className="codebar">
        <b>{lang || "text"}</b>
        <button
          title="显示行号"
          aria-pressed={numbers}
          disabled={wrap}
          onClick={() => count(!numbers)}
        >
          <ListOrdered />
        </button>
        <button
          title="自动换行"
          aria-pressed={wrap}
          onClick={() => toggle(!wrap)}
        >
          <WrapText />
        </button>
        <button title="展开代码" onClick={() => open(true)}>
          <Maximize2 />
        </button>
        <CopyCode read={() => raw} />
      </div>
      {code}
      {lines > 16 && (
        <button className="more-code" onClick={() => expand(!long)}>
          {long ? "收起代码" : "显示全部 " + lines + " 行"}
        </button>
      )}
      <Modal
        open={full}
        title={lang || "代码"}
        description={lines + " 行"}
        wide
        onClose={() => open(false)}
      >
        <div className="reading">
          <div className="snippet">{code}</div>
        </div>
      </Modal>
    </div>
  );
}
type Node = {
  type: string;
  position?: { start: { line: number }; end: { line: number } };
  tagName?: string;
  properties?: Record<string, string>;
  value?: string;
  children?: Node[];
};
function preserveSpacing() {
  return (tree: Node) => {
    const output: Node[] = [];
    let previous: number | undefined;
    function gap(line: number, trailing = false) {
      const count = emptyParagraphs(
        line - (previous ?? 1),
        previous === undefined,
        trailing,
      );
      if (count)
        output.push({
          type: "element",
          tagName: "div",
          properties: {
            className: "note-gap",
            style: "height:" + count * 2.56 + "em",
          },
          children: [],
        });
    }
    for (const child of tree.children || []) {
      if (child.position && child.type !== "text") {
        gap(child.position.start.line);
        previous = child.position.end.line;
      }
      // A hard break already contains a br element. Avoid displaying its extra LF.
      // 硬换行已有 br 元素，去掉渲染器补的换行符。
      if (child.tagName === "p")
        child.children?.forEach((node, i, all) => {
          if (node.type === "text" && all[i - 1]?.tagName === "br")
            node.value = node.value?.replace(/^\n/, "");
        });
      output.push(child);
    }
    if (tree.position) gap(tree.position.end.line, true);
    tree.children = output;
  };
}
function colorBlocks() {
  return (tree: Node) => {
    let colors: string[][] | undefined;
    function paint(node: Node) {
      if (node.type !== "element") return;
      if (!["ul", "ol"].includes(node.tagName || "")) {
        const pair = colors?.shift();
        if (pair)
          node.properties = {
            ...node.properties,
            "data-ink": pair[0],
            "data-paper": pair[1],
          };
      }
      for (const child of node.children || [])
        if (["li", "ol", "ul"].includes(child.tagName || "")) paint(child);
    }
    for (const child of tree.children || []) {
      if (child.type === "raw") colors = blockColors(child.value || "");
      if (child.type === "element" && colors) {
        paint(child);
        colors = undefined;
      }
    }
  };
}
function highlightMarks() {
  function visit(n: Node) {
    if (!n.children || ["code", "pre"].includes(n.tagName || "")) return;
    n.children = n.children.flatMap((child): Node[] => {
      if (child.type !== "text" || !child.value?.includes("==")) {
        visit(child);
        return [child];
      }
      return child.value.split(/(==[^=\n]+==)/g).map((part, i) =>
        i % 2
          ? {
              type: "element",
              tagName: "mark",
              properties: {},
              children: [{ type: "text", value: part.slice(2, -2) }],
            }
          : { type: "text", value: part },
      );
    });
  }
  return visit;
}
function InlineImage({ src, alt }: { src: string; alt: string }) {
  const [error, fail] = useState(false),
    width = alt.match(/\|(\d+)$/)?.[1];
  if (error || !src || !/^https?:\/\/|^\/(?!\/)/i.test(src))
    return <span className="missing-image">图片不可用 · {alt}</span>;
  return (
    <MediaImage
      src={src}
      alt={alt.replace(/\|\d+$/, "") || "图片"}
      width={800}
      height={500}
      style={{ width: width ? Math.min(+width, 2400) : "auto", height: "auto" }}
      onError={() => fail(true)}
      referrerPolicy="no-referrer"
    />
  );
}
export function Markdown({
  source,
  publicOnly = false,
  friendBlock,
  posts = [],
}: {
  source: string;
  publicOnly?: boolean;
  friendBlock?: ReactNode;
  posts?: { title: string; slug: string }[];
}) {
  const { outline, refs } = inspectNote(source);
  const body = replaceRefs(source, refs, (r) => {
    if (!r.wiki) return;
    const dest = wikiTarget(r.url, posts);
    if (dest && !r.image) return resourceLink(r, dest);
  });
  const titles: Components = {};
  if (friendBlock)
    titles.p = ({ children, node, ...attrs }) => {
      if (
        node?.children.length === 1 &&
        node.children[0].type === "text" &&
        node.children[0].value.trim() === "{{friends}}"
      )
        return <>{friendBlock}</>;
      return <p {...attrs}>{children}</p>;
    };
  for (const Tag of ["h1", "h2", "h3", "h4", "h5", "h6"] as const) {
    titles[Tag] = ({ node, children, ...attrs }) => (
      <Tag
        {...attrs}
        id={outline.find((h) => h.line === node?.position?.start.line)?.id}
      >
        {children}
      </Tag>
    );
  }
  const asset = (id: string) =>
    "/api/v1/" +
    (publicOnly ? "" : "admin/") +
    "files/" +
    encodeURIComponent(id.slice(6)) +
    "/bytes";
  return (
    <div className="reading">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={[
          rehypeHighlight,
          highlightMarks,
          colorBlocks,
          preserveSpacing,
        ]}
        skipHtml
        urlTransform={(url) =>
          /^asset:[\w-]+$/.test(url) ? url : defaultUrlTransform(url)
        }
        components={{
          ...titles,
          img: ({ src, alt }) => {
            const url = typeof src === "string" ? src : "";
            return (
              <InlineImage
                key={url}
                src={url.startsWith("asset:") ? asset(url) : url}
                alt={alt || ""}
              />
            );
          },
          a: ({ href, children }) =>
            href?.startsWith("asset:") ? (
              <a href={asset(href)} download>
                {children || "下载附件"}
              </a>
            ) : (
              <a href={href}>{children}</a>
            ),
          blockquote: ({ children, node, ...attrs }) => {
            void node;
            const kind = textOf(children)
              .trim()
              .match(/^\[!(\w+)\]/)?.[1];
            return (
              <blockquote
                {...attrs}
                className={kind ? "callout" : ""}
                data-kind={kind?.toLowerCase()}
              >
                {children}
              </blockquote>
            );
          },
          pre: ({ children }) => <CodeBlock>{children}</CodeBlock>,
          table: ({ children }) => (
            <div
              className="my-6 min-w-0 overflow-x-auto"
              tabIndex={0}
              role="region"
              aria-label="表格横向滚动"
            >
              <table>{children}</table>
            </div>
          ),
        }}
      >
        {body}
      </ReactMarkdown>
    </div>
  );
}
