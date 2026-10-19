"use client";
import dynamic from "next/dynamic";
import Image from "next/image";
import { useEffect, useState } from "react";
import DOMPurify from "dompurify";
import {
  parseOffice,
  previewLease,
  type OfficePreview,
} from "@/lib/preview-runtime";
import type { Asset } from "@/lib/api/types";
import { organizationPath, assetBytes } from "@/lib/api/client";
import { Modal } from "../ui/modal";
import { Button } from "../ui/button";
import { Markdown } from "../markdown";
const PdfReader = dynamic(() => import("../workspace/pdf-reader"), {
  ssr: false,
  loading: () => <p role="status">正在加载 PDF…</p>,
});
export const fileBytes = (org: string, id: string) =>
  "/api/v1" +
  organizationPath(org) +
  "/files/" +
  encodeURIComponent(id) +
  "/bytes";
export function FilePreview({
  asset,
  organization,
  onClose,
}: {
  asset: Asset;
  organization: string;
  onClose: () => void;
}) {
  const [content, setContent] = useState<{
      file: Blob;
      url: string;
      text?: string;
      office?: OfficePreview;
      signal: AbortSignal;
    }>(),
    [error, setError] = useState(""),
    [sheet, setSheet] = useState(0),
    [page, setPage] = useState(1),
    [zoom, setZoom] = useState(1);
  const extension = asset.name.split(".").at(-1)?.toLowerCase() ?? "";
  useEffect(() => {
    const lease = previewLease();
    let url = "";
    async function load() {
      if (asset.size > 20 * 1024 * 1024)
        throw new Error("文件超过 20 MiB 预览限额，请下载查看。");
      const file = await assetBytes(
        fileBytes(organization, asset.id),
        20 * 1024 * 1024,
        lease.signal,
      );
      url = URL.createObjectURL(file);
      const value: {
        file: Blob;
        url: string;
        text?: string;
        office?: OfficePreview;
        signal: AbortSignal;
      } = { file, url, signal: lease.signal };
      if (["txt", "md"].includes(extension)) {
        if (file.size > 1024 * 1024)
          throw new Error("文本超过 1 MiB 预览限额。");
        value.text = new TextDecoder("utf-8", { fatal: true }).decode(
          await file.arrayBuffer(),
        );
      } else if (["docx", "xlsx"].includes(extension)) {
        value.office = await parseOffice(
          file,
          extension as "docx" | "xlsx",
          lease.signal,
        );
        if (value.office.html)
          value.office.html = DOMPurify.sanitize(value.office.html, {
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
      }
      if (!lease.signal.aborted) setContent(value);
    }
    void load().catch((e) => {
      if (!lease.signal.aborted) setError(e.message);
    });
    return () => {
      lease.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [asset.id, asset.generation, asset.size, extension, organization]);
  const chosen = content?.office?.sheets?.[sheet];
  return (
    <Modal
      open
      wide
      title={asset.name}
      onClose={onClose}
      description="只读安全预览；附件 ID 始终引用最新内容。"
    >
      <div className="space-y-4">
        {error ? (
          <p role="alert">{error}</p>
        ) : !content ? (
          <p role="status">正在读取文件…</p>
        ) : asset.kind === "image" ? (
          <>
            <div className="flex gap-2">
              <Button
                disabled={zoom <= 0.5}
                onClick={() => setZoom(zoom - 0.25)}
              >
                缩小
              </Button>
              <Button disabled={zoom >= 3} onClick={() => setZoom(zoom + 0.25)}>
                放大
              </Button>
              <Button onClick={() => setZoom(1)}>适应窗口</Button>
            </div>
            <div className="max-h-[60dvh] overflow-auto">
              <Image
                unoptimized
                src={content.url}
                alt={asset.name}
                width={1200}
                height={800}
                style={{
                  width: zoom * 100 + "%",
                  maxWidth: "none",
                  height: "auto",
                }}
              />
            </div>
          </>
        ) : extension === "pdf" ? (
          <PdfReader file={content.file} signal={content.signal} />
        ) : content.text !== undefined ? (
          extension === "md" ? (
            <Markdown source={content.text} organizationID={organization} />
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
            <label>
              工作表
              <select
                value={sheet}
                onChange={(e) => {
                  setSheet(Number(e.target.value));
                  setPage(1);
                }}
              >
                {content.office?.sheets?.map((s, i) => (
                  <option key={i} value={i}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
            <div className="max-h-[55dvh] overflow-auto">
              <table>
                <tbody>
                  {chosen.rows
                    .slice((page - 1) * 100, page * 100)
                    .map((row, i) => (
                      <tr key={i}>
                        {row.map((v, j) => (
                          <td
                            className="max-w-64 break-words border p-2"
                            key={j}
                          >
                            {v}
                          </td>
                        ))}
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
            <Button disabled={page === 1} onClick={() => setPage(page - 1)}>
              上一页
            </Button>
            <span>第 {page} 页</span>
            <Button
              disabled={page * 100 >= chosen.rows.length}
              onClick={() => setPage(page + 1)}
            >
              下一页
            </Button>
          </>
        ) : (
          <p>此格式不执行或解包，请下载查看。</p>
        )}
        <a
          href={fileBytes(organization, asset.id)}
          download={asset.name}
          className="underline"
        >
          下载文件
        </a>
      </div>
    </Modal>
  );
}
