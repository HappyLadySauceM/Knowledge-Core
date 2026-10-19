"use client";
import dynamic from "next/dynamic";
import Image from "next/image";
import { useEffect, useState } from "react";
import DOMPurify from "dompurify";
import { useDemo } from "../prototype-context";
import { Markdown } from "../markdown";
import { assetKinds, sizeLabel } from "@/lib/demo/workspace-store";
import { Button } from "../ui/button";
import { Modal, Selection } from "./common";
import {
  parseOffice,
  previewLease,
  type OfficePreview,
} from "@/lib/preview-runtime";
const PdfReader = dynamic(() => import("./pdf-reader"), {
  ssr: false,
  loading: () => <p role="status">正在加载 PDF 阅读器…</p>,
});

function FileViewerSession({
  id,
  onClose,
}: {
  id: string;
  onClose: () => void;
}) {
  const { store, state } = useDemo(),
    asset = state.assets.find((a) => a.id === id && store.canReadAsset(a));
  const token = store.editToken(id);
  const [content, setContent] = useState<{
      file?: Blob;
      text?: string;
      office?: OfficePreview;
      url?: string;
      signal?: AbortSignal;
      error?: string;
    }>(),
    [zoom, setZoom] = useState(1),
    [sheet, setSheet] = useState("0"),
    [page, setPage] = useState(1);
  const extension = asset?.name.split(".").at(-1)?.toLowerCase() ?? "";
  useEffect(() => {
    const lease = previewLease();
    let url = "";
    const run = async () => {
      if (!asset) throw new Error("文件不存在或无权访问。");
      const file = store.fileBody(id);
      url = URL.createObjectURL(file);
      const base = { file, url, signal: lease.signal };
      if (["txt", "md"].includes(extension)) {
        if (file.size > 1048576)
          throw new Error("文本超过 1 MiB 预览限额，请下载查看。");
        const text = new TextDecoder("utf-8", { fatal: true }).decode(
          await file.arrayBuffer(),
        );
        if (!lease.signal.aborted) setContent({ ...base, text });
      } else if (extension === "docx" || extension === "xlsx") {
        const office = await parseOffice(file, extension, lease.signal);
        if (office.html)
          office.html = DOMPurify.sanitize(office.html, {
            ALLOWED_TAGS: [
              "p",
              "h1",
              "h2",
              "h3",
              "h4",
              "h5",
              "h6",
              "ul",
              "ol",
              "li",
              "table",
              "thead",
              "tbody",
              "tr",
              "td",
              "th",
              "strong",
              "em",
              "br",
              "span",
            ],
            ALLOWED_ATTR: [],
          });
        if (!lease.signal.aborted) setContent({ ...base, office });
      } else if (!lease.signal.aborted) setContent(base);
    };
    void run().catch((error) => {
      if (!lease.signal.aborted)
        setContent({
          url: url || asset?.preview,
          error:
            asset?.kind === "image" && asset.preview
              ? undefined
              : error.message,
        });
    });
    return () => {
      lease.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [store, id, token, state.actorId, extension, asset]);
  const chosen = content?.office?.sheets?.[Number(sheet)],
    rows = chosen?.rows.slice((page - 1) * 100, page * 100);
  const image = asset?.kind === "image" ? asset.preview : undefined;
  return (
    <Modal
      wide
      open
      title={asset?.name ?? "文件不可访问"}
      onClose={onClose}
      description="只读预览；附件引用始终显示最新内容。"
    >
      {!asset ? (
        <p role="alert">文件不存在或无权访问。</p>
      ) : (
        <div className="space-y-4">
          <p className="text-xs text-muted-foreground">
            类型：{assetKinds[asset.kind]} · {sizeLabel(asset.size)} · 可见性：
            {asset.visibility === "public" ? "公开" : "私有"}
          </p>
          {image ? (
            <>
              <div className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  disabled={zoom <= 0.5}
                  onClick={() => setZoom(zoom - 0.25)}
                >
                  缩小
                </Button>
                <Button
                  size="sm"
                  disabled={zoom >= 3}
                  onClick={() => setZoom(zoom + 0.25)}
                >
                  放大
                </Button>
                <Button size="sm" onClick={() => setZoom(1)}>
                  适应窗口
                </Button>
              </div>
              <div className="max-h-[60dvh] overflow-auto">
                <Image
                  unoptimized
                  width={1200}
                  height={800}
                  src={image}
                  alt={asset.name}
                  style={{
                    width: zoom * 100 + "%",
                    maxWidth: "none",
                    height: "auto",
                  }}
                  className="mx-auto object-contain"
                />
              </div>
            </>
          ) : content?.error ? (
            <p role="alert">{content.error}</p>
          ) : !content ? (
            <p role="status">正在读取文件…</p>
          ) : extension === "pdf" && content.file && content.signal ? (
            <PdfReader file={content.file} signal={content.signal} />
          ) : content.text !== undefined ? (
            extension === "md" ? (
              <Markdown source={content.text} />
            ) : (
              <pre className="max-h-[60dvh] overflow-auto whitespace-pre-wrap break-words">
                {content.text}
              </pre>
            )
          ) : content.office?.html !== undefined ? (
            <div
              className="reading max-h-[60dvh] overflow-auto"
              dangerouslySetInnerHTML={{ __html: content.office.html }}
            />
          ) : chosen ? (
            <>
              <Selection
                label="工作表"
                value={sheet}
                onChange={(v) => {
                  setSheet(v);
                  setPage(1);
                }}
                options={content.office!.sheets!.map((s, i) => ({
                  value: String(i),
                  label: s.name,
                }))}
              />
              <div className="max-h-[55dvh] overflow-auto">
                <table className="w-full text-sm">
                  <tbody>
                    {rows?.map((row, i) => (
                      <tr key={i}>
                        {row.map((cell, j) => (
                          <td
                            key={j}
                            className="max-w-64 border p-2 break-words"
                          >
                            {cell}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="flex gap-2">
                <Button
                  size="sm"
                  disabled={page === 1}
                  onClick={() => setPage(page - 1)}
                >
                  上一页
                </Button>
                <span>第 {page} 页 · 每页 100 行，最多 50 列</span>
                <Button
                  size="sm"
                  disabled={page * 100 >= chosen.rows.length}
                  onClick={() => setPage(page + 1)}
                >
                  下一页
                </Button>
              </div>
            </>
          ) : (
            <p>{asset.mime} · 此格式不提供内容预览。</p>
          )}
          <section className="border-t pt-3 text-xs">
            <h3 className="font-semibold">引用位置</h3>
            {store.references(id).map((r) => (
              <p key={r}>{r}</p>
            ))}
            {!store.references(id).length && <p>暂无引用</p>}
          </section>
          {content?.url && (
            <a
              href={content.url}
              download={asset.name}
              className="text-sm text-primary underline"
            >
              下载文件
            </a>
          )}
        </div>
      )}
    </Modal>
  );
}

export function FileViewer({
  id,
  onClose,
}: {
  id: string;
  onClose: () => void;
}) {
  const { store, state } = useDemo();
  const asset = state.assets.find((a) => a.id === id && store.canReadAsset(a));
  return (
    <FileViewerSession
      key={[
        id,
        store.editToken(id),
        state.actorId,
        Boolean(asset),
        asset?.name,
        asset?.status,
      ].join(":")}
      id={id}
      onClose={onClose}
    />
  );
}
