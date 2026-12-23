"use client";
import { ReferenceCard } from "../reference-card";
import { ask } from "../desk-data";
import Image from "next/image";
import { useState, useRef, useEffect, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, assetBytes, message, uploadBytes } from "@/lib/api/client";
import { useSession } from "@/lib/api/queries";
import type { Asset, AssetReference, Upload } from "@/lib/api/types";
import { Button } from "../ui/button";
import { Card, CardContent } from "../ui/card";
import { Badge } from "../ui/badge";
import {
  ZoomIn,
  ArrowUpRight,
  Globe,
  Download,
  Copy,
  Link2,
  Pencil,
  UploadCloud,
  Trash2,
  Lock,
  Eye,
  Files as FilesIcon,
  FileText,
  Image as ImageIcon,
  Package,
} from "lucide-react";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "../ui/sheet";
import { Modal } from "../ui/modal";
import { useGuard } from "../providers";
import { FilePreview, fileBytes } from "./file-preview";
const MiB = 1024 * 1024;
const kinds = {
  image: "图片",
  document: "文档",
  archive: "压缩包",
  other: "其他",
};
export function AssetPicker({
  onPick,
  onClose,
  publicImage = false,
  title,
}: {
  onPick: (asset: Asset) => void;
  onClose: () => void;
  publicImage?: boolean;
  title?: string;
}) {
  const [previewAsset, previewFile] = useState<Asset>();
  const user = useSession(),
    [offset, setOffset] = useState(0),
    [search, setSearch] = useState("");
  const query = useQuery({
    queryKey: ["files", user.data?.id, "picker", offset, search, publicImage],
    queryFn: ({ signal }) =>
      api<Asset[]>(
        "/admin/files?" +
          new URLSearchParams({
            q: search,
            offset: String(offset),
            limit: "50",
            ...(publicImage ? { kind: "image", visibility: "public" } : {}),
          }),
        { signal },
      ),
  });
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent className="writer-sheet media-picker">
        <SheetTitle>
          {title ?? (publicImage ? "选择封面图片" : "选择附件")}
        </SheetTitle>
        <SheetDescription>
          {publicImage
            ? "仅显示公开图片"
            : "点击文件插入正文，点击放大图标查看原图"}
        </SheetDescription>
        <input
          className="rounded-lg border p-3 text-sm"
          placeholder="搜索文件"
          aria-label="搜索文件"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            setOffset(0);
          }}
        />
        <div className="sheet-scroll" key={offset + search}>
          {query.error ? (
            <p role="alert">{message(query.error)}</p>
          ) : query.isPending ? (
            <p>正在读取…</p>
          ) : !query.data.length ? (
            <p>没有匹配的文件</p>
          ) : (
            <div className="picker-grid">
              {query.data.map((a) => (
                <div key={a.id}>
                  <button onClick={() => onPick(a)} title={a.name}>
                    {a.kind === "image" ? (
                      <Image
                        unoptimized
                        alt=""
                        width={240}
                        height={150}
                        src={fileBytes(a.id)}
                      />
                    ) : (
                      <FileText />
                    )}
                    <strong>{a.name}</strong>
                    <small>
                      {a.visibility === "public" ? "公开" : "私有"} ·{" "}
                      {kinds[a.kind as keyof typeof kinds] || "文件"}
                    </small>
                  </button>
                  {a.kind === "image" && (
                    <button
                      aria-label={"预览图片 " + a.name}
                      className="magnify"
                      onClick={() => previewFile(a)}
                    >
                      <ZoomIn size={17} />
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
        <div className="sheet-actions">
          <Button
            variant="outline"
            disabled={!offset}
            onClick={() => setOffset(offset - 50)}
          >
            上一页
          </Button>
          第 {1 + offset / 50} 页
          <Button
            variant="outline"
            disabled={(query.data?.length ?? 0) < 50}
            onClick={() => setOffset(offset + 50)}
          >
            下一页
          </Button>
        </div>
        {previewAsset && (
          <FilePreview
            key={previewAsset.id}
            asset={previewAsset}
            onClose={() => previewFile(undefined)}
            images={query.data?.filter((a) => a.kind === "image")}
            navigate={previewFile}
          />
        )}
      </SheetContent>
    </Sheet>
  );
}
export function Files() {
  const [grid, view] = useState(true),
    [detail, inspect] = useState("");
  const user = useSession(),
    client = useQueryClient(),
    guard = useGuard(),
    [offset, setOffset] = useState(0),
    [q, setQ] = useState(""),
    [kind, setKind] = useState(""),
    [visibility, setVisibility] = useState(""),
    [selected, setSelected] = useState<string[]>([]),
    [preview, setPreview] = useState<Asset>(),
    [edit, setEdit] = useState<{ asset?: Asset; text: string }>(),
    [rename, setRename] = useState<Asset>(),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    [busy, setBusy] = useState(false),
    [transferring, setTransferring] = useState(false),
    [progress, setProgress] = useState(0);
  const clickTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  useEffect(() => () => clearTimeout(clickTimer.current), []);
  const active = useRef<
    { controller: AbortController; id?: string; path: string } | undefined
  >(undefined);
  useEffect(
    () => () => {
      active.current?.controller.abort();
    },
    [],
  );
  useEffect(() => {
    guard.setDirty(busy);
    return () => guard.setDirty(false);
  }, [busy, guard]);
  const path = "/admin";
  const query = useQuery({
    queryKey: ["files", user.data?.id, q, kind, visibility, offset],
    enabled: !!user.data,
    queryFn: ({ signal }) =>
      api<Asset[]>(
        path +
          "/files?" +
          new URLSearchParams({
            q,
            kind,
            visibility,
            offset: String(offset),
            limit: "50",
          }),
        { signal },
      ),
  });
  async function refresh() {
    setSelected([]);
    await client.invalidateQueries({ queryKey: ["files"] });
  }
  async function action(work: () => Promise<unknown>) {
    if (busy) return;
    setBusy(true);
    setError("");
    setStatus("");
    try {
      await work();
      await refresh();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  async function transfer(
    file: Blob,
    name: string,
    asset?: Asset,
    textEdit = false,
  ) {
    const controller = new AbortController();
    active.current = { controller, path };
    setTransferring(true);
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
          text_edit: textEdit,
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
      setTransferring(false);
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
  async function upload(files: FileList | null, asset?: Asset) {
    if (!files?.length) return;
    const all = Array.from(files);
    if (
      all.length > 30 ||
      all.some((f) => f.size > 20 * MiB) ||
      all.reduce((s, f) => s + f.size, 0) > 100 * MiB
    ) {
      setError("每批最多 30 个文件，每文件 20 MiB，总计 100 MiB。");
      return;
    }
    if (
      asset?.visibility === "public" &&
      !(await ask("替换公开附件将立即影响所有公开引用，是否确认？"))
    )
      return;
    await action(async () => {
      const results: string[] = [];
      for (const f of all) {
        try {
          await transfer(f, asset?.name ?? f.name, asset);
          results.push(f.name + "：已保存");
        } catch (e) {
          results.push(f.name + "：" + message(e));
          if (e instanceof DOMException && e.name === "AbortError") break;
        }
      }
      setStatus(results.join("\n"));
    });
  }
  async function batch(operation: "public" | "private" | "delete") {
    if (!selected.length) return;
    if (
      operation === "delete" &&
      !(await ask("确认删除选中文件？已有引用的文件会逐项拒绝。"))
    )
      return;
    await action(async () => {
      const results = await api<{ id: string; error?: string }[]>(
        path + "/files/batch",
        {
          method: "POST",
          body: {
            action: operation,
            items: query.data
              ?.filter((a) => selected.includes(a.id))
              .map((a) => ({ id: a.id, expected_generation: a.generation })),
          },
        },
      );
      setStatus(
        results
          .map(
            (r) =>
              `${query.data?.find((a) => a.id === r.id)?.name ?? r.id}：${r.error ?? "已完成"}`,
          )
          .join("\n"),
      );
    });
  }
  async function editText(asset: Asset) {
    await action(async () => {
      if (asset.size > MiB || !/\.(txt|md)$/i.test(asset.name))
        throw new Error("仅支持不超过 1 MiB 的 UTF-8 txt/md 文件。");
      const body = await assetBytes(
        fileBytes(asset.id),
        MiB,
        new AbortController().signal,
      );
      setEdit({
        asset,
        text: new TextDecoder("utf-8", { fatal: true }).decode(
          await body.arrayBuffer(),
        ),
      });
    });
  }
  if (!user.data) return null;
  return (
    <section
      className="space-y-6"
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault();
        if (!busy) void upload(e.dataTransfer.files);
      }}
    >
      <button className="float-right solid" onClick={() => view(!grid)}>
        {grid ? "列表视图" : "网格视图"}
      </button>
      <h1 className="flex items-center gap-3 text-2xl font-semibold">
        <FilesIcon className="size-6 text-primary" aria-hidden="true" />
        媒体库
      </h1>
      <p className="text-sm text-muted-foreground">
        拖入文件即可上传。单个文件最多 20 MiB，每批最多 30 个、共 100
        MiB。重传后所有引用同步更新，不保留旧版。
      </p>
      <Card className="lg:grid lg:grid-cols-[190px_minmax(0,1fr)]">
        <aside
          aria-label="附件分类"
          className="hidden border-r bg-muted/20 p-4 lg:block"
        >
          <p className="mb-4 px-3 text-xs font-medium text-muted-foreground">
            文件类别
          </p>
          <div className="space-y-2">
            {[["", "所有附件"], ...Object.entries(kinds)].map(
              ([value, name]) => (
                <Button
                  key={value}
                  variant={kind === value ? "secondary" : "ghost"}
                  aria-pressed={kind === value}
                  className="w-full justify-start"
                  onClick={() => {
                    setKind(value);
                    setOffset(0);
                    setSelected([]);
                  }}
                >
                  {name}
                </Button>
              ),
            )}
          </div>
        </aside>
        <div className="min-w-0">
          <CardContent className="space-y-5">
            <div className="flex flex-wrap items-center gap-3 border-b pb-5">
              <label className="inline-flex min-h-11 cursor-pointer items-center rounded-lg border bg-primary px-4 py-2 text-sm font-medium text-primary-foreground focus-within:ring-2 focus-within:ring-ring">
                上传文件
                <input
                  aria-label="上传文件"
                  className="sr-only"
                  type="file"
                  multiple
                  disabled={busy}
                  onChange={(e) => {
                    void upload(e.target.files);
                    e.currentTarget.value = "";
                  }}
                />
              </label>
              <Button disabled={busy} onClick={() => setEdit({ text: "" })}>
                新建文本
              </Button>
              <input
                aria-label="搜索文件"
                value={q}
                onChange={(e) => {
                  setQ(e.target.value);
                  setOffset(0);
                  setSelected([]);
                }}
                className="min-h-11 min-w-0 flex-1 rounded-lg border border-input bg-background px-3 py-2 text-sm"
                placeholder="搜索文件名"
              />
              <select
                aria-label="文件类别"
                className="min-h-11 rounded-md border border-input bg-background px-3 text-sm lg:hidden"
                value={kind}
                onChange={(e) => {
                  setKind(e.target.value);
                  setOffset(0);
                  setSelected([]);
                }}
              >
                <option value="">全部类别</option>
                {Object.entries(kinds).map(([v, n]) => (
                  <option key={v} value={v}>
                    {n}
                  </option>
                ))}
              </select>
              <select
                aria-label="文件可见性"
                className="min-h-11 rounded-lg border border-input bg-background px-3 text-sm"
                value={visibility}
                onChange={(e) => {
                  setVisibility(e.target.value);
                  setOffset(0);
                  setSelected([]);
                }}
              >
                <option value="">全部可见性</option>
                <option value="public">公开</option>
                <option value="private">私有</option>
              </select>
            </div>
            {transferring && (
              <div className="space-y-3 rounded-xl border bg-card p-5">
                <p role="status">
                  正在处理 · 字节传输 {progress}%{" "}
                  <Button variant="outline" onClick={cancel}>
                    中止上传
                  </Button>
                </p>
                <progress
                  className="h-2 w-full accent-primary"
                  value={progress}
                  max={100}
                  aria-label="上传字节进度"
                />
              </div>
            )}
            {error && <p role="alert">{error}</p>}
            {status && (
              <div
                role="status"
                className="space-y-2 rounded-xl border bg-muted/20 p-5 text-sm leading-7"
              >
                {status.split("\n").map((line, index) => (
                  <p className="break-words" key={index}>
                    {line}
                  </p>
                ))}
              </div>
            )}
            {selected.length > 0 && (
              <div className="flex flex-wrap items-center gap-2">
                <span className="mr-2 text-sm text-muted-foreground">
                  已选择 {selected.length} / 30 项
                </span>
                <Button
                  variant="outline"
                  disabled={busy || !selected.length}
                  onClick={() => void batch("public")}
                >
                  批量公开
                </Button>
                <Button
                  disabled={busy || !selected.length}
                  variant="outline"
                  onClick={() => void batch("private")}
                >
                  批量转私有
                </Button>
                <Button
                  disabled={busy || !selected.length}
                  variant="outline"
                  className="text-destructive"
                  onClick={() => void batch("delete")}
                >
                  批量删除
                </Button>
              </div>
            )}
            {query.error ? (
              <p role="alert">{message(query.error)}</p>
            ) : query.isPending ? (
              <p>正在读取文件…</p>
            ) : !query.data?.length ? (
              <p>暂无文件</p>
            ) : (
              <ul className={grid ? "media-grid" : "divide-y border-y"}>
                {query.data.map((a) => (
                  <li
                    key={a.id}
                    onClick={(e) => {
                      if (
                        e.target instanceof Element &&
                        e.currentTarget.contains(e.target) &&
                        !e.target.closest("button,input,a,label")
                      )
                        inspect(a.id);
                    }}
                    className="min-w-0 space-y-4 py-5 first:pt-4 last:pb-4"
                  >
                    {grid && a.kind === "image" && (
                      <button
                        className="thumbnail"
                        onClick={() => inspect(a.id)}
                      >
                        <Image
                          src={fileBytes(a.id)}
                          alt={a.name}
                          width={380}
                          height={190}
                          unoptimized
                        />
                      </button>
                    )}
                    <div className="flex flex-wrap items-center gap-3">
                      <input
                        type="checkbox"
                        aria-label={"选择 " + a.name}
                        disabled={
                          busy ||
                          (selected.length >= 30 && !selected.includes(a.id))
                        }
                        checked={selected.includes(a.id)}
                        onChange={(e) =>
                          setSelected(
                            e.target.checked
                              ? [...selected, a.id]
                              : selected.filter((id) => id !== a.id),
                          )
                        }
                      />
                      {a.kind === "image" ? (
                        <ImageIcon
                          className="size-5 shrink-0 text-primary"
                          aria-hidden="true"
                        />
                      ) : a.kind === "archive" ? (
                        <Package
                          className="size-5 shrink-0 text-muted-foreground"
                          aria-hidden="true"
                        />
                      ) : (
                        <FileText
                          className="size-5 shrink-0 text-muted-foreground"
                          aria-hidden="true"
                        />
                      )}
                      <button
                        className="min-w-0 break-all text-left font-semibold action-link"
                        title="单击查看详情，双击重命名"
                        onClick={(e) => {
                          clearTimeout(clickTimer.current);
                          if (!e.detail) inspect(a.id);
                          else if (e.detail === 1)
                            clickTimer.current = setTimeout(
                              () => inspect(a.id),
                              320,
                            );
                        }}
                        onDoubleClick={() => {
                          clearTimeout(clickTimer.current);
                          setRename(a);
                        }}
                      >
                        {a.name}
                      </button>
                      <span className="text-xs leading-6 text-muted-foreground">
                        {kinds[a.kind]} · {(a.size / MiB).toFixed(2)} MiB ·{" "}
                        <Badge variant="outline">
                          {a.visibility === "public" ? "公开" : "私有"}
                        </Badge>{" "}
                      </span>
                    </div>
                    <Sheet
                      open={detail === a.id}
                      onOpenChange={(v) => inspect(v ? a.id : "")}
                    >
                      <SheetContent className="media-detail">
                        <header>
                          <SheetTitle
                            className="flex items-center gap-3 break-all"
                            title="双击重命名"
                            onDoubleClick={() => setRename(a)}
                          >
                            {a.kind === "image" ? (
                              <ImageIcon className="shrink-0 text-primary" />
                            ) : (
                              <FileText className="shrink-0 text-primary" />
                            )}
                            {a.name}
                          </SheetTitle>
                          <SheetDescription>
                            {a.mime} · {(a.size / MiB).toFixed(2)} MiB ·{" "}
                            <span className="stage">
                              {a.visibility === "public" ? "公开" : "私有"}
                            </span>
                          </SheetDescription>
                        </header>
                        <div className="sheet-scroll media-body">
                          {a.kind === "image" && (
                            <button
                              title="放大预览"
                              onClick={() => setPreview(a)}
                            >
                              <Image
                                alt={a.name}
                                src={fileBytes(a.id)}
                                unoptimized
                                width={460}
                                height={320}
                                className="w-full rounded-xl max-h-80 object-contain bg-muted"
                              />
                            </button>
                          )}
                          {error && <p role="alert">{error}</p>}
                          {status && <p role="status">{status}</p>}
                          <div className="flex flex-wrap gap-2">
                            <Button
                              variant="secondary"
                              onClick={() => setPreview(a)}
                            >
                              <Eye size={16} />
                              预览
                            </Button>
                            <a
                              href={fileBytes(a.id)}
                              download={a.name}
                              className="inline-flex gap-2 min-h-10 items-center rounded-lg border px-4 py-2 text-sm hover:bg-accent"
                            >
                              <Download size={16} />
                              下载
                            </a>
                            <Button
                              variant="outline"
                              onClick={() =>
                                void navigator.clipboard
                                  .writeText(
                                    `${a.kind === "image" ? "!" : ""}[${a.name.replaceAll("[", "").replaceAll("]", "")}](asset:${a.id})`,
                                  )
                                  .then(
                                    () => setStatus("已复制稳定 ID 引用"),
                                    () =>
                                      setError("复制失败，请检查剪贴板权限。"),
                                  )
                              }
                            >
                              <Copy size={16} />
                              复制引用
                            </Button>
                          </div>
                          <div className="grid gap-2">
                            <b>
                              文件链接
                              {a.visibility !== "public" && " · 仅站主可访问"}
                            </b>
                            <div className="file-address">
                              <input
                                readOnly
                                aria-label="文件链接"
                                value={fileLink(a)}
                                onFocus={(e) => e.target.select()}
                              />
                              <a
                                href={fileLink(a)}
                                aria-label="打开文件链接"
                                target="_blank"
                                rel="noreferrer"
                              >
                                <ArrowUpRight size={16} />
                              </a>
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() =>
                                  navigator.clipboard
                                    .writeText(fileLink(a))
                                    .then(
                                      () => setStatus("链接已复制"),
                                      () => setError("无法写入剪贴板"),
                                    )
                                }
                              >
                                <Link2 />
                                复制链接
                              </Button>
                            </div>
                          </div>
                          <References asset={a} />
                        </div>
                        <footer>
                          <h3 className="font-semibold">管理附件</h3>
                          <div className="mt-2 flex flex-wrap gap-2">
                            <Button
                              variant="outline"
                              disabled={busy}
                              onClick={() => setRename(a)}
                            >
                              <Pencil size={16} />
                              重命名
                            </Button>
                            {/\.(txt|md)$/i.test(a.name) && (
                              <Button
                                variant="outline"
                                disabled={busy}
                                onClick={() => void editText(a)}
                              >
                                编辑文本
                              </Button>
                            )}
                            <label className="inline-flex gap-2 min-h-10 cursor-pointer items-center rounded-lg border px-4 py-2 text-sm focus-within:ring-2 focus-within:ring-ring">
                              <UploadCloud size={16} />
                              重传
                              <input
                                className="sr-only"
                                aria-label={"重传 " + a.name}
                                type="file"
                                disabled={busy}
                                onChange={(e) => {
                                  void upload(e.target.files, a);
                                  e.currentTarget.value = "";
                                }}
                              />
                            </label>
                            <Button
                              variant="outline"
                              disabled={busy}
                              onClick={() =>
                                void action(async () => {
                                  await api(path + "/files/" + a.id, {
                                    method: "PATCH",
                                    body: {
                                      visibility:
                                        a.visibility === "public"
                                          ? "private"
                                          : "public",
                                      expected_generation: a.generation,
                                    },
                                  });
                                })
                              }
                            >
                              {a.visibility === "public" ? <Lock /> : <Globe />}
                              {a.visibility === "public"
                                ? "转为私有"
                                : "设为公开"}
                            </Button>
                            <Button
                              variant="outline"
                              className="text-destructive"
                              disabled={busy}
                              onClick={async () => {
                                if (await ask("确认删除 " + a.name + "？"))
                                  void action(() =>
                                    api(path + "/files/" + a.id, {
                                      method: "DELETE",
                                      body: {
                                        expected_generation: a.generation,
                                      },
                                    }),
                                  );
                              }}
                            >
                              <Trash2 size={16} />
                              删除
                            </Button>
                          </div>
                        </footer>
                      </SheetContent>
                    </Sheet>
                  </li>
                ))}
              </ul>
            )}
            <div className="flex items-center gap-3">
              <Button
                variant="outline"
                disabled={offset === 0}
                onClick={() => {
                  setOffset(offset - 50);
                  setSelected([]);
                }}
              >
                上一页
              </Button>
              <span>第 {offset / 50 + 1} 页</span>
              <Button
                variant="outline"
                disabled={(query.data?.length ?? 0) < 50}
                onClick={() => {
                  setOffset(offset + 50);
                  setSelected([]);
                }}
              >
                下一页
              </Button>
            </div>
          </CardContent>
        </div>
      </Card>
      {preview && (
        <FilePreview
          key={preview.id + ":" + preview.generation}
          asset={preview}
          images={(query.data || []).filter((a) => a.kind === "image")}
          navigate={setPreview}
          onClose={() => setPreview(undefined)}
        />
      )}
      {edit && (
        <TextEditor
          initial={edit}
          onClose={() => setEdit(undefined)}
          onSaved={() => {
            setEdit(undefined);
            void refresh();
          }}
        />
      )}
      {rename && (
        <Modal
          open
          title="重命名附件"
          description="修改文件名不会改变文件链接和已有引用。"
          onClose={() => setRename(undefined)}
        >
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              const name = new FormData(e.currentTarget).get("name");
              void action(async () => {
                await api(path + "/files/" + rename.id, {
                  method: "PATCH",
                  body: { name, expected_generation: rename.generation },
                });
                setRename(undefined);
              });
            }}
          >
            <label>
              文件名
              <input
                name="name"
                className="w-full border p-2"
                required
                defaultValue={rename.name}
              />
            </label>
            {error && <p role="alert">{error}</p>}
            <Button disabled={busy}>保存名称</Button>
          </form>
        </Modal>
      )}
    </section>
  );
}
function fileLink(a: Asset) {
  return (
    location.origin +
    (a.visibility === "public"
      ? "/api/v1/files/" + a.id + "/bytes"
      : fileBytes(a.id))
  );
}
function References({ asset }: { asset: Asset }) {
  const query = useQuery({
    queryKey: ["file-references", asset.id],
    queryFn: ({ signal }) =>
      api<AssetReference[]>("/admin/files/" + asset.id + "/references", {
        signal,
      }),
  });
  return (
    <>
      <section className="references">
        <h3>
          <span>引用位置</span>
          {query.data && <small>{query.data.length} 处</small>}
        </h3>
        {query.error ? (
          <p role="alert">
            {message(query.error)}{" "}
            <button
              className="action-link"
              onClick={() => void query.refetch()}
            >
              重试
            </button>
          </p>
        ) : query.isPending ? (
          <p role="status">正在读取…</p>
        ) : query.data?.length ? (
          <ul>
            {query.data.map((r) => (
              <li key={r.kind + r.id + r.slot}>
                <ReferenceCard
                  title={r.title}
                  articleId={r.kind === "article" ? r.id : undefined}
                >
                  {r.slot === "appearance" ? (
                    <Badge variant="secondary">站点外观</Badge>
                  ) : (
                    <>
                      <Badge variant="secondary">
                        {r.slot.startsWith("revision:")
                          ? "修订 " + r.slot.split(":")[1]
                          : "已发布"}
                      </Badge>
                      <Badge variant="outline">
                        {r.slot.endsWith(":cover") ? "封面" : "正文"}
                      </Badge>
                    </>
                  )}
                  {r.public && (
                    <Badge variant="outline" className="text-primary">
                      公开
                    </Badge>
                  )}
                </ReferenceCard>
              </li>
            ))}
          </ul>
        ) : (
          <p>暂无可读引用</p>
        )}
      </section>
    </>
  );
}
function TextEditor({
  initial,
  onClose,
  onSaved,
}: {
  initial: { asset?: Asset; text: string };
  onClose: () => void;
  onSaved: () => void;
}) {
  const [text, setText] = useState(initial.text),
    [name, setName] = useState(initial.asset?.name ?? "未命名.md"),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    guard = useGuard();
  const dirty =
    text !== initial.text || name !== (initial.asset?.name ?? "未命名.md");
  useEffect(() => {
    guard.setDirty(dirty || busy);
    return () => guard.setDirty(false);
  }, [dirty, busy, guard]);
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (new TextEncoder().encode(text).byteLength > MiB) {
      setError("文本不能超过 1 MiB。");
      return;
    }
    if (
      initial.asset?.visibility === "public" &&
      !(await ask("保存将替换全部公开引用的内容，是否确认？"))
    )
      return;
    setBusy(true);
    setError("");
    let upload: Upload | undefined;
    const path = "/admin";
    try {
      const file = new Blob([text], { type: "text/plain;charset=utf-8" });
      upload = await api<Upload>(path + "/uploads", {
        method: "POST",
        body: {
          name,
          size: file.size,
          asset_id: initial.asset?.id,
          expected_generation: initial.asset?.generation,
          confirm_public_replacement: initial.asset?.visibility === "public",
          text_edit: true,
        },
      });
      await uploadBytes(
        path + "/uploads/" + upload.id + "/bytes",
        file,
        new AbortController().signal,
        () => {},
      );
      upload = undefined;
      guard.setDirty(false);
      onSaved();
    } catch (e) {
      setError(message(e));
    } finally {
      if (upload)
        await api(path + "/uploads/" + upload.id, { method: "DELETE" }).catch(
          () => {},
        );
      setBusy(false);
    }
  }
  return (
    <Modal
      open
      wide
      title={initial.asset ? "编辑文本" : "新建文本"}
      description="仅 UTF-8 txt/md；保存采用写入代次校验，不会覆盖并发修改。"
      onClose={async () => {
        if (!busy && (!dirty || (await ask("放弃未保存文本？")))) onClose();
      }}
    >
      <form className="space-y-3" onSubmit={submit}>
        <label className="block">
          文件名
          <input
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full border p-2"
          />
        </label>
        <label className="block">
          文本内容
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            className="min-h-72 w-full border p-2 font-mono"
          />
        </label>
        {error && (
          <p role="alert">
            {error} 本地内容仍保留，可复制后重新打开服务器文件核对。
          </p>
        )}
        <Button disabled={busy}>保存文本</Button>
      </form>
    </Modal>
  );
}
