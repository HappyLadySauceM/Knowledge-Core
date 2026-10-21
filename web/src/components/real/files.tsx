"use client";
import { useState, useRef, useEffect, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  api,
  assetBytes,
  message,
  organizationPath,
  uploadBytes,
} from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { Asset, AssetReference, Upload } from "@/lib/api/types";
import { Button } from "../ui/button";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "../ui/card";
import { Badge } from "../ui/badge";
import {
  Files as FilesIcon,
  FileText,
  Image as ImageIcon,
  Package,
} from "lucide-react";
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
  organization,
  onPick,
  onClose,
  publicImage = false,
}: {
  organization: string;
  onPick: (asset: Asset) => void;
  onClose: () => void;
  publicImage?: boolean;
}) {
  const { user } = useOrganization(),
    [offset, setOffset] = useState(0),
    [search, setSearch] = useState("");
  const query = useQuery({
    queryKey: [
      "files",
      user.data?.id,
      organization,
      "picker",
      offset,
      search,
      publicImage,
    ],
    queryFn: ({ signal }) =>
      api<Asset[]>(
        organizationPath(organization) +
          "/files?" +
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
    <Modal
      open
      title="选择附件"
      onClose={onClose}
      description={
        publicImage
          ? "只显示当前可读的公开位图；保存时服务端再次校验。"
          : "插入稳定附件 ID，替换内容会影响所有引用。"
      }
    >
      <div className="space-y-3">
        <label>
          搜索文件
          <input
            className="w-full border p-2"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setOffset(0);
            }}
          />
        </label>
        {query.error ? (
          <p role="alert">{message(query.error)}</p>
        ) : query.isPending ? (
          <p>正在读取…</p>
        ) : (
          <ul className="space-y-2">
            {!query.data?.length && (
              <li className="rounded-xl border border-dashed p-6 text-sm text-muted-foreground">
                暂无符合条件的可读附件。
              </li>
            )}
            {query.data?.map((a) => (
              <li key={a.id}>
                <Button
                  className="h-auto min-h-11 w-full justify-start whitespace-normal break-words text-left"
                  variant="ghost"
                  onClick={() => onPick(a)}
                >
                  {a.name} · {a.visibility === "public" ? "公开" : "私有"}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <Button disabled={!offset} onClick={() => setOffset(offset - 50)}>
          上一页
        </Button>
        <Button
          disabled={(query.data?.length ?? 0) < 50}
          onClick={() => setOffset(offset + 50)}
        >
          下一页
        </Button>
      </div>
    </Modal>
  );
}
export function Files() {
  const { organization, user } = useOrganization(),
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
    [refs, setRefs] = useState<Asset>(),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    [busy, setBusy] = useState(false),
    [progress, setProgress] = useState(0);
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
  const path = organization ? organizationPath(organization.id) : "";
  const query = useQuery({
    queryKey: [
      "files",
      user.data?.id,
      organization?.id,
      q,
      kind,
      visibility,
      offset,
    ],
    enabled: !!organization,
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
      !window.confirm("替换公开附件将立即影响所有公开引用，是否确认？")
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
      !window.confirm("确认删除选中文件？已有引用的文件会逐项拒绝。")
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
        fileBytes(organization!.id, asset.id),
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
  if (!organization) return null;
  return (
    <section className="space-y-6">
      <h1 className="flex items-center gap-3 text-2xl font-semibold">
        <FilesIcon className="size-6 text-primary" aria-hidden="true" />
        文件
      </h1>
      <p className="text-sm text-muted-foreground">
        稳定附件 ID 指向最新字节，不提供文件历史。每批最多 30 个、单文件 20
        MiB、总计 100 MiB；组织配额由服务器原子校验。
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
          <p className="mt-8 px-3 text-xs leading-6 text-muted-foreground">
            仅列出当前有权限读取的附件。引用与覆盖始终由服务端校验。
          </p>
        </aside>
        <div className="min-w-0">
          <CardHeader>
            <div>
              <CardTitle>附件目录</CardTitle>
              <CardDescription>
                查找、预览与管理分开，避免误操作。
              </CardDescription>
            </div>
          </CardHeader>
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
            {busy && (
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
            <div className="flex flex-wrap items-center gap-2">
              <span className="mr-2 text-sm text-muted-foreground">
                已选择 {selected.length} 项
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
            {query.error ? (
              <p role="alert">{message(query.error)}</p>
            ) : query.isPending ? (
              <p>正在读取文件…</p>
            ) : !query.data?.length ? (
              <p>暂无文件</p>
            ) : (
              <ul className="divide-y border-y">
                {query.data.map((a) => (
                  <li
                    key={a.id}
                    className="min-w-0 space-y-4 py-5 first:pt-4 last:pb-4"
                  >
                    <div className="flex flex-wrap items-center gap-3">
                      <input
                        type="checkbox"
                        aria-label={"选择 " + a.name}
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
                      <strong className="min-w-0 break-words">{a.name}</strong>
                      <span className="text-xs leading-6 text-muted-foreground">
                        {kinds[a.kind]} · {(a.size / MiB).toFixed(2)} MiB ·{" "}
                        <Badge variant="outline">
                          {a.visibility === "public" ? "公开" : "私有"}
                        </Badge>{" "}
                        · 代次 {a.generation}
                      </span>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      <Button variant="secondary" onClick={() => setPreview(a)}>
                        预览
                      </Button>
                      <a
                        href={fileBytes(organization.id, a.id)}
                        download={a.name}
                        className="inline-flex min-h-11 items-center rounded-lg border px-4 py-2 text-sm hover:bg-accent"
                      >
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
                              () => setError("复制失败，请检查剪贴板权限。"),
                            )
                        }
                      >
                        复制引用
                      </Button>
                      <Button variant="outline" onClick={() => setRefs(a)}>
                        引用位置
                      </Button>
                    </div>
                    <details className="rounded-lg bg-muted/20 p-3">
                      <summary className="cursor-pointer text-sm font-medium text-muted-foreground">
                        管理附件
                      </summary>
                      <div className="mt-4 flex flex-wrap gap-2">
                        <Button
                          variant="outline"
                          disabled={busy}
                          onClick={() => setRename(a)}
                        >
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
                        <label className="inline-flex min-h-11 cursor-pointer items-center rounded-lg border px-4 py-2 text-sm focus-within:ring-2 focus-within:ring-ring">
                          同 ID 覆盖
                          <input
                            className="sr-only"
                            aria-label={"覆盖 " + a.name}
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
                          {a.visibility === "public" ? "转为私有" : "设为公开"}
                        </Button>
                        <Button
                          variant="outline"
                          className="text-destructive"
                          disabled={busy}
                          onClick={() => {
                            if (window.confirm("确认删除 " + a.name + "？"))
                              void action(() =>
                                api(path + "/files/" + a.id, {
                                  method: "DELETE",
                                  body: { expected_generation: a.generation },
                                }),
                              );
                          }}
                        >
                          删除
                        </Button>
                      </div>
                    </details>
                  </li>
                ))}
              </ul>
            )}
            <div className="flex gap-3">
              <Button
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
          organization={organization.id}
          onClose={() => setPreview(undefined)}
        />
      )}
      {refs && (
        <References
          asset={refs}
          organization={organization.id}
          onClose={() => setRefs(undefined)}
        />
      )}
      {edit && (
        <TextEditor
          initial={edit}
          organization={organization.id}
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
          description="名称修改也需要当前写入代次，不改变附件 ID。"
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
function References({
  asset,
  organization,
  onClose,
}: {
  asset: Asset;
  organization: string;
  onClose: () => void;
}) {
  const query = useQuery({
    queryKey: ["file-references", organization, asset.id],
    queryFn: ({ signal }) =>
      api<AssetReference[]>(
        organizationPath(organization) + "/files/" + asset.id + "/references",
        { signal },
      ),
  });
  return (
    <Modal
      open
      title={asset.name + " 的引用"}
      description="仅列出当前有权限读取的消费方；其他私有引用仍会阻止删除。"
      onClose={onClose}
    >
      {query.error ? (
        <p role="alert">{message(query.error)}</p>
      ) : query.isPending ? (
        <p>正在读取…</p>
      ) : query.data?.length ? (
        <ul>
          {query.data.map((r) => (
            <li key={r.kind + r.id + r.slot}>
              {r.title} · {r.slot}
              {r.public ? " · 公开" : ""}
            </li>
          ))}
        </ul>
      ) : (
        <p>暂无可读引用</p>
      )}
    </Modal>
  );
}
function TextEditor({
  initial,
  organization,
  onClose,
  onSaved,
}: {
  initial: { asset?: Asset; text: string };
  organization: string;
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
      !window.confirm("保存将替换全部公开引用的内容，是否确认？")
    )
      return;
    setBusy(true);
    setError("");
    let upload: Upload | undefined;
    const path = organizationPath(organization);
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
      onClose={() => {
        if (!busy && (!dirty || window.confirm("放弃未保存文本？"))) onClose();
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
