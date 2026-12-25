"use client";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { FileText, UploadCloud, X } from "lucide-react";
import { api, uploadBytes, message } from "@/lib/api/client";
import type { Asset, Upload } from "@/lib/api/types";
import { ask } from "../desk-data";
import { Button } from "../ui/button";
import { Modal } from "../ui/modal";

const MiB = 1024 * 1024;
const path = "/admin";
const labels = { image: "图片", audio: "音频", video: "视频", file: "文件" };
export type UploadKind = keyof typeof labels;

export function UploadWindow({
  uploadSingle,
  initial = [],
  replacement,
  kind = "file",
  single = false,
  onBusy,
  onClose,
  onSaved,
  children,
}: {
  uploadSingle?: (file: File) => Promise<void>;
  initial?: File[];
  replacement?: Asset;
  kind?: UploadKind;
  single?: boolean;
  onBusy: (value: boolean) => void;
  onClose: () => void;
  onSaved: (assets: Asset[], files: File[]) => void;
  children?: ReactNode;
}) {
  const client = useQueryClient();
  const one = single || !!replacement;
  function validate(files: File[]) {
    if (one && files.length > 1) return "只能选择一个文件，请先移除已选文件。";
    if (
      files.length > 30 ||
      files.some((f) => f.size > 20 * MiB) ||
      files.reduce((sum, f) => sum + f.size, 0) > 100 * MiB
    )
      return "本次添加失败。每批最多 30 个，每个最多 20 MiB，合计最多 100 MiB。";
    if (
      kind !== "file" &&
      files.some((f) =>
        kind === "image"
          ? !["image/png", "image/jpeg", "image/webp", "image/gif"].includes(
              f.type,
            )
          : !f.type.startsWith(kind + "/"),
      )
    )
      return "请选择支持的" + labels[kind] + "文件。";
    return "";
  }
  const [error, setError] = useState(() => validate(initial));
  const [queue, setQueue] = useState<File[]>(() => (error ? [] : initial));
  const [current, setCurrent] = useState(0);
  const [dragging, drag] = useState(false);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState(0);
  const active = useRef<
    { controller: AbortController; id?: string; path: string } | undefined
  >(undefined);
  useEffect(
    () => () => {
      active.current?.controller.abort();
    },
    [],
  );
  async function transfer(file: Blob, name: string, asset?: Asset) {
    const controller = new AbortController();
    active.current = { controller, path };

    setProgress(0);
    let upload: Upload | undefined;
    try {
      upload = await api<Upload>(path + "/uploads", {
        method: "POST",
        body: {
          name,
          size: file.size,
          asset_id: asset?.id,
          expected_generation: asset?.generation,
          confirm_public_replacement: asset?.visibility === "public",
        },
        signal: controller.signal,
      });
      active.current.id = upload.id;
      const result = await uploadBytes<Asset>(
        path + "/uploads/" + upload.id + "/bytes",
        file,
        controller.signal,
        setProgress,
      );
      upload = undefined;
      return result;
    } finally {
      if (upload)
        await api(path + "/uploads/" + upload.id, { method: "DELETE" }).catch(
          () => {},
        );
      active.current = undefined;
    }
  }
  function cancel() {
    active.current?.controller.abort();
    if (active.current?.id)
      void api(active.current.path + "/uploads/" + active.current.id, {
        method: "DELETE",
      }).catch(() => {});
  }

  function addFiles(files: FileList) {
    drag(false);
    if (busy || !files.length) return;
    const next = [...queue, ...Array.from(files)];
    const problem = validate(next);
    setError(problem);
    if (!problem) setQueue(next);
  }
  async function upload() {
    if (!queue?.length || busy) return;
    if (
      replacement?.visibility === "public" &&
      !(await ask("替换公开附件将立即影响所有公开引用，是否确认？"))
    )
      return;
    setCurrent(0);
    setBusy(true);
    onBusy(true);
    setError("");
    try {
      const remaining: File[] = [];
      const failures: string[] = [];
      const saved: Asset[] = [];
      const uploaded: File[] = [];
      for (const [index, file] of queue.entries()) {
        setCurrent(index);
        try {
          if (uploadSingle) {
            await uploadSingle(file);
            continue;
          }
          saved.push(
            await transfer(file, replacement?.name ?? file.name, replacement),
          );
          uploaded.push(file);
        } catch (e) {
          if (e instanceof DOMException && e.name === "AbortError") {
            remaining.push(...queue.slice(index));
            failures.push("上传已中止，可继续上传剩余文件。");
            break;
          }
          remaining.push(file);
          failures.push(file.name + "：" + message(e));
        }
      }
      if (saved.length) {
        void client.invalidateQueries({ queryKey: ["/admin/dashboard"] });
        void client.invalidateQueries({ queryKey: ["files"] });
        onSaved(saved, uploaded);
      }
      if (remaining.length) {
        setQueue(remaining);
        setError(failures.join("\n"));
      } else onClose();
    } finally {
      setBusy(false);
      onBusy(false);
    }
  }
  return (
    <Modal
      open
      title={replacement ? "重传文件" : "上传" + labels[kind]}
      description={
        replacement
          ? "替换 " + replacement.name + "，所有引用将同步更新。"
          : one
            ? "请选择一个文件，最大 20 MiB。"
            : "每批最多 30 个文件，单个最多 20 MiB，合计最多 100 MiB。"
      }
      onClose={() => {
        if (!busy) onClose();
      }}
    >
      <div
        className="grid min-w-0 gap-4"
        onDrop={(e) => {
          e.preventDefault();
          e.stopPropagation();
          addFiles(e.dataTransfer.files);
        }}
        onPaste={(e) => {
          if (e.clipboardData.files.length) {
            e.preventDefault();
            addFiles(e.clipboardData.files);
          }
        }}
        onDragOver={(e) => {
          e.preventDefault();
          if (!busy) drag(true);
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null))
            drag(false);
        }}
      >
        {!busy && (
          <div
            tabIndex={0}
            role="group"
            aria-label="文件拖放区"
            data-dragging={dragging}
            className="flex flex-col items-center gap-2 rounded-xl border-2 border-dashed border-primary/35 bg-primary/5 px-4 py-8 text-center transition-colors data-[dragging=true]:border-primary data-[dragging=true]:bg-primary/15"
          >
            <UploadCloud className="mb-1 size-9 text-primary" />
            <strong>
              {replacement ? "拖入一个替换文件" : "将文件拖到这里"}
            </strong>
            <span className="text-sm text-muted-foreground">
              也可以复制文件后在此粘贴
            </span>
            <label className="hidden cursor-pointer rounded-lg border bg-card px-4 py-2 text-sm [@media(pointer:coarse)]:block">
              从设备选择
              <input
                className="sr-only"
                type="file"
                multiple={!one}
                accept={kind === "file" ? undefined : kind + "/*"}
                onChange={(e) => {
                  if (e.target.files) addFiles(e.target.files);
                  e.target.value = "";
                }}
              />
            </label>
          </div>
        )}
        {!!queue.length && (
          <div className="max-h-[32dvh] divide-y overflow-y-auto">
            {queue.map((file, i) => (
              <div key={i} className="flex items-center gap-3 py-2 text-sm">
                <FileText className="size-4 shrink-0 text-primary" />
                <span className="min-w-0 flex-1 truncate" title={file.name}>
                  {file.name}
                </span>
                <small>{(file.size / MiB).toFixed(2)} MiB</small>
                {!busy && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={"移除 " + file.name}
                    onClick={() => {
                      setQueue(queue.filter((_, j) => j !== i));
                      setError("");
                    }}
                  >
                    <X />
                  </Button>
                )}
              </div>
            ))}
          </div>
        )}
        {error && (
          <p
            role="alert"
            className="whitespace-pre-wrap break-all text-sm text-destructive"
          >
            {error}
          </p>
        )}
        {busy && uploadSingle ? (
          <p role="status">正在保存头像…</p>
        ) : busy ? (
          <div className="space-y-2">
            <p role="status" className="truncate text-sm">
              正在上传 {current + 1}/{queue.length} · {progress}% ·{" "}
              {queue[current]?.name}
            </p>
            <progress
              className="h-2 w-full accent-primary"
              value={progress}
              max={100}
              aria-label="上传字节进度"
            />
            <Button variant="outline" onClick={cancel}>
              中止上传
            </Button>
          </div>
        ) : (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <small className="mr-auto">
              {queue.length} 个文件 ·{" "}
              {(queue.reduce((n, f) => n + f.size, 0) / MiB).toFixed(2)} MiB
            </small>
            <Button variant="outline" onClick={onClose}>
              取消
            </Button>
            <Button disabled={!queue.length} onClick={() => void upload()}>
              开始上传
            </Button>
          </div>
        )}
        {!busy && !queue.length && children}
      </div>
    </Modal>
  );
}
