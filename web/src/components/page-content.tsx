import type { PageInput } from "@/lib/api/types";
import { ProjectFrame } from "./project-frame";
import { Markdown } from "./markdown";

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
    : hero
      ? "100svh"
      : page.layout === "standalone"
        ? "100dvh"
        : "80dvh";
  if (page.format === "bundle")
    return (
      <ProjectFrame
        key={page.source}
        source={page.source}
        title={page.title}
        preview={preview}
        height={height}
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
