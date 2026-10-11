"use client";
import { Children, isValidElement, useState, type ReactNode } from "react";
import ReactMarkdown, { defaultUrlTransform } from "react-markdown";
import remarkGfm from "remark-gfm";
import { Check, Copy } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useDemo } from "./providers";
import Image from "next/image";
import dynamic from "next/dynamic";
const FileViewer = dynamic(
  () => import("./workspace/file-viewer").then((m) => m.FileViewer),
  { ssr: false },
);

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
export const headingID = (text: string) =>
  `section-${text
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .trim()
    .replace(/\s+/g, "-")}`;
export function headings(
  source: string,
): { text: string; id: string; level: number }[] {
  let fenced = false;
  const result: { text: string; id: string; level: number }[] = [];
  for (const line of source.split("\n")) {
    if (/^\s*(```|~~~)/.test(line)) {
      fenced = !fenced;
      continue;
    }
    const match = !fenced && /^(#{2,3})\s+(.+?)\s*#*\s*$/.exec(line);
    if (match) {
      const text = match[2].replace(/[*_`]/g, "");
      result.push({ text, id: headingID(text), level: match[1].length });
    }
  }
  return result;
}
function CodeBlock({ children }: { children: ReactNode }) {
  const [copied, setCopied] = useState(false),
    [failed, setFailed] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(textOf(children).replace(/\n$/, ""));
      setCopied(true);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }
  return (
    <div className="group relative my-6 min-w-0">
      <div className="absolute right-2 top-2 z-10">
        <Button
          size="sm"
          variant="outline"
          aria-label="复制代码"
          onClick={copy}
          className="h-7 bg-card text-xs"
        >
          {copied ? <Check className="size-3" /> : <Copy className="size-3" />}
          {failed ? "复制失败" : copied ? "已复制" : "复制"}
        </Button>
      </div>
      <pre>{children}</pre>
    </div>
  );
}

// One inert Markdown renderer is shared by published reading and live draft preview; raw HTML is discarded.
// 已发布阅读与实时草稿预览共用不可执行的 Markdown 渲染器；原始 HTML 被丢弃。
export function Markdown({
  source,
  publicOnly = false,
}: {
  source: string;
  publicOnly?: boolean;
}) {
  return (
    <div className="reading">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        urlTransform={(url) =>
          /^asset:[\w-]+$/.test(url)
            ? url
            : defaultUrlTransform(url)
        }
        components={{
          img: ({ src, alt }) => {
            const url = typeof src === "string" ? src : "";
            return url.startsWith("asset:") ? (
              <DemoAsset url={url} alt={alt} image publicOnly={publicOnly} />
            ) : url ? (
              <Image
                unoptimized
                src={url}
                alt={alt || "图片"}
                width={800}
                height={500}
              />
            ) : (
              <span>图片不可用</span>
            );
          },
          a: ({ href, children }) =>
            href?.startsWith("asset:") ? (
              <DemoAsset url={href} publicOnly={publicOnly} />
            ) : (
              <a href={href}>{children}</a>
            ),
          h2: ({ children }) => (
            <h2 id={headingID(textOf(children))}>{children}</h2>
          ),
          h3: ({ children }) => (
            <h3 id={headingID(textOf(children))}>{children}</h3>
          ),
          pre: ({ children }) => <CodeBlock>{children}</CodeBlock>,
          table: ({ children }) => (
            <div className="my-6 overflow-x-auto">
              <table>{children}</table>
            </div>
          ),
        }}
      >
        {source}
      </ReactMarkdown>
    </div>
  );
}

function DemoAsset({
  url,
  alt,
  image = false,
  publicOnly,
}: {
  url: string;
  alt?: string;
  image?: boolean;
  publicOnly: boolean;
}) {
  const { state, store } = useDemo();
  const [open, setOpen] = useState(false);
  const reference = /^asset:([\w-]+)$/.exec(url),
    id = reference?.[1];
  const file = state.assets.find(
    (a) =>
      a.id === id &&
      (publicOnly ? a.visibility === "public" : store.canReadAsset(a)),
  );
  const version = file?.status === "ready" ? file : undefined;
  if (image)
    return version?.kind === "image" && version.preview ? (
      <>
        <button
          onClick={() => setOpen(true)}
          aria-label={"查看 " + version.name}
        >
          <Image
            unoptimized
            src={version.preview}
            alt={alt || version.name}
            width={800}
            height={500}
          />
        </button>
        {open && <FileViewer id={version.id} onClose={() => setOpen(false)} />}
      </>
    ) : (
      <span className="text-sm text-muted-foreground">
        素材不可用或无权查看
      </span>
    );
  return (
    <>
      <button
        disabled={!version}
        onClick={() => setOpen(true)}
        className="inline-flex rounded border bg-muted px-3 py-1 text-sm"
      >
        附件：
        {version ? version.name : "不可用或无权查看"} · 本地演示
      </button>
      {open && version && (
        <FileViewer id={version.id} onClose={() => setOpen(false)} />
      )}
    </>
  );
}
