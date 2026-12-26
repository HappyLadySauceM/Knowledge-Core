"use client";
import { useEffect, useRef, useState } from "react";
import * as pdfjs from "pdfjs-dist";
import type { PDFDocumentProxy } from "pdfjs-dist";
import { Button } from "../ui/button";
pdfjs.GlobalWorkerOptions.workerSrc = new URL(
  "pdfjs-dist/build/pdf.worker.min.mjs",
  import.meta.url,
).toString();
export default function PdfReader({
  file,
  signal,
}: {
  file: Blob;
  signal: AbortSignal;
}) {
  const [doc, setDoc] = useState<PDFDocumentProxy>(),
    [page, setPage] = useState(1),
    [scale, setScale] = useState(1),
    [error, setError] = useState("");
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    let live = true,
      task: ReturnType<typeof pdfjs.getDocument> | undefined;
    const cancel = () => {
      live = false;
      void task?.destroy();
    };
    const timer = setTimeout(() => {
      if (live) setError("PDF 解析超时。");
      cancel();
    }, 20000);
    signal.addEventListener("abort", cancel, { once: true });
    void file
      .arrayBuffer()
      .then(async (data) => {
        if (!live || signal.aborted) return;
        task = pdfjs.getDocument({
          data: new Uint8Array(data),
          disableFontFace: true,
          enableXfa: false,
        });
        const value = await task.promise;
        clearTimeout(timer);
        if (live) setDoc(value);
        else await task.destroy();
      })
      .catch(() => {
        clearTimeout(timer);
        if (live) setError("PDF 损坏、加密或不受支持，请下载查看。");
      });
    return () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", cancel);
      cancel();
    };
  }, [file, signal]);
  useEffect(() => {
    if (!doc) return;
    let live = true,
      rendering:
        | ReturnType<Awaited<ReturnType<PDFDocumentProxy["getPage"]>>["render"]>
        | undefined;
    void doc
      .getPage(page)
      .then((p) => {
        if (!live || !canvas.current) return;
        const viewport = p.getViewport({ scale });
        if (viewport.width * viewport.height > 16000000)
          throw new Error("页面尺寸过大。");
        canvas.current.width = viewport.width;
        canvas.current.height = viewport.height;
        rendering = p.render({ canvas: canvas.current, viewport });
        return rendering.promise;
      })
      .catch(() => {
        if (live) setError("PDF 页面无法渲染。");
      });
    return () => {
      live = false;
      rendering?.cancel();
    };
  }, [doc, page, scale]);
  return (
    <div className="space-y-3">
      {error ? (
        <p role="alert">{error}</p>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              disabled={page <= 1}
              onClick={() => setPage(page - 1)}
            >
              上一页
            </Button>
            <span>
              {page} / {doc?.numPages ?? "…"}
            </span>
            <Button
              size="sm"
              disabled={!doc || page >= doc.numPages}
              onClick={() => setPage(page + 1)}
            >
              下一页
            </Button>
            <Button
              size="sm"
              disabled={scale <= 0.5}
              onClick={() => setScale(scale - 0.25)}
            >
              缩小
            </Button>
            <Button
              size="sm"
              disabled={scale >= 2}
              onClick={() => setScale(scale + 0.25)}
            >
              放大
            </Button>
          </div>
          <div className="max-h-[60dvh] overflow-auto">
            <canvas
              ref={canvas}
              aria-label="PDF 页面"
              className="mx-auto max-w-full"
            />
          </div>
        </>
      )}
    </div>
  );
}
