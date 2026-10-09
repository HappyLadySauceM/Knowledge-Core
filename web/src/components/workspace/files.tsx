"use client";
import { useRef, useState } from "react";
import Image from "next/image";
import {
  Archive,
  File,
  FileText,
  FolderOpen,
  ImageIcon,
  LayoutGrid,
  List,
  Plus,
  Search,
  Upload,
} from "lucide-react";
import { useDemo } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Badge } from "../ui/badge";
import { assetKinds, sizeLabel } from "@/lib/demo/workspace-store";
import type { Asset, AssetKind, Folder } from "@/lib/demo/types";
import { assetVersion } from "@/lib/demo/assets";
import {
  Field,
  ListPager,
  Modal,
  ModuleEmpty,
  ModulePage,
  Selection,
  useAction,
} from "./common";

export function AssetPreview({
  asset,
  compact = false,
  revision,
}: {
  asset: Asset;
  compact?: boolean;
  revision?: number;
}) {
  const version = assetVersion(asset, revision);
  const Icon = {
    image: ImageIcon,
    document: FileText,
    archive: Archive,
    other: File,
  }[asset.kind];
  return version?.kind === "image" && version.preview ? (
    <Image
      unoptimized
      src={version.preview}
      alt={version.name}
      width={800}
      height={500}
      className={`${compact ? "size-10 rounded-md" : "h-40 w-full rounded-lg"} object-cover`}
    />
  ) : (
    <div
      className={`flex items-center justify-center rounded-lg ${compact ? "size-10" : "h-40 w-full"} ${asset.kind === "archive" ? "bg-secondary text-secondary-foreground" : "bg-accent text-accent-foreground"}`}
    >
      <Icon className={compact ? "size-5" : "size-10"} />
    </div>
  );
}
export function AssetPicker({
  open,
  onClose,
  onSelect,
  imageOnly = false,
  publicOnly = false,
}: {
  open: boolean;
  onClose: () => void;
  onSelect: (asset: Asset) => void;
  imageOnly?: boolean;
  publicOnly?: boolean;
}) {
  const { store, state } = useDemo();
  const [query, setQuery] = useState("");
  const files = state.assets.filter(
    (a) =>
      a.status === "ready" &&
      store.canReadAsset(a) &&
      (!imageOnly || a.kind === "image") &&
      (!publicOnly || a.visibility === "public") &&
      a.name.includes(query),
  );
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="选择素材"
      description={
        publicOnly
          ? "仅显示可公开的图片；私有素材须先在文件管理中明确公开。"
          : "仅显示当前演示身份可访问的就绪文件。"
      }
    >
      <Field label="搜索素材">
        <Input value={query} onChange={(e) => setQuery(e.target.value)} />
      </Field>
      <div className="grid max-h-[50vh] grid-cols-2 gap-3 overflow-y-auto">
        {files.map((a) => (
          <button
            key={a.id}
            onClick={() => {
              onSelect(a);
              onClose();
            }}
            className="min-w-0 rounded-lg border p-2 text-left hover:border-primary"
          >
            <AssetPreview asset={a} />
            <p className="mt-2 truncate text-xs font-medium">{a.name}</p>
            <p className="mt-1 text-[10px] text-muted-foreground">
              {assetKinds[a.kind]} ·{" "}
              {a.visibility === "public" ? "公开" : "私有"}
            </p>
          </button>
        ))}
      </div>
      {!files.length && <ModuleEmpty title="没有可用素材" />}
    </Modal>
  );
}

export function FilesPage() {
  const { store, state } = useDemo(),
    action = useAction();
  const [type, setType] = useState<AssetKind | "all">("all"),
    [layout, setLayout] = useState("grid"),
    [folder, setFolder] = useState("all"),
    [query, setQuery] = useState(""),
    [sort, setSort] = useState("name"),
    [page, setPage] = useState(1),
    [selected, setSelected] = useState<string[]>([]),
    [detail, setDetail] = useState<string>(""),
    [name, setName] = useState(""),
    [target, setTarget] = useState(""),
    [moving, setMoving] = useState(false),
    [editingFolder, setEditingFolder] = useState<Folder | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const replacement = useRef<HTMLInputElement>(null);
  const [previewRevision, setPreviewRevision] = useState<number>();
  const assets =
    state.scenario === "empty"
      ? []
      : state.assets
          .filter(
            (a) =>
              store.canReadAsset(a) &&
              (type === "all" || a.kind === type) &&
              (folder === "all" || a.folder === folder) &&
              a.name.toLowerCase().includes(query.toLowerCase()),
          )
          .sort((a, b) =>
            sort === "size"
              ? b.size - a.size
              : a.name < b.name
                ? -1
                : a.name > b.name
                  ? 1
                  : 0,
          );
  const file = state.assets.find((a) => a.id === detail);
  function folderName(f: Folder) {
    const parents: string[] = [f.name],
      seen = new Set([f.id]);
    let p = f.parent;
    while (p && !seen.has(p)) {
      seen.add(p);
      const parent = state.folders.find((f) => f.id === p);
      if (!parent) break;
      parents.unshift(parent.name);
      p = parent.parent;
    }
    return parents.join(" / ");
  }
  const folderOptions = [
    { value: "", label: "根目录" },
    ...state.folders.map((f) => ({ value: f.id, label: folderName(f) })),
  ];
  async function add(files: File[]) {
    await action.run(
      () => store.addFiles(files, folder === "all" ? "" : folder),
      "文件已加入演示队列，仅保留在浏览器内存。 ",
    );
  }
  function toggle(id: string) {
    setSelected(
      selected.includes(id)
        ? selected.filter((v) => v !== id)
        : [...selected, id],
    );
  }
  return (
    <ModulePage
      title="文件管理"
      description="把素材放在合适的位置。图片、文档和压缩包分别浏览，文件夹组织归属，引用保护避免内容失效。"
      message={action.message}
      actions={
        <>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              setEditingFolder({
                id: crypto.randomUUID(),
                name: "",
                parent: folder === "all" ? "" : folder,
              })
            }
          >
            <Plus className="size-4" />
            新建文件夹
          </Button>
          <Button size="sm" onClick={() => input.current?.click()}>
            <Upload className="size-4" />
            添加文件
          </Button>
          <input
            type="file"
            multiple
            className="hidden"
            ref={input}
            aria-label="本地文件选择"
            onChange={(e) => {
              void add(Array.from(e.target.files ?? []));
              e.target.value = "";
            }}
          />
        </>
      }
    >
      <div className="flex flex-wrap gap-2">
        {[["all", "全部文件"], ...Object.entries(assetKinds)].map(
          ([value, label]) => (
            <Button
              key={value}
              size="sm"
              variant={type === value ? "default" : "outline"}
              aria-pressed={type === value}
              onClick={() => {
                setType(value as typeof type);
                setLayout(
                  value === "image" || value === "all" ? "grid" : "list",
                );
                setPage(1);
                setSelected([]);
              }}
            >
              {label}
            </Button>
          ),
        )}
      </div>
      <div className="grid gap-3 lg:grid-cols-[210px_minmax(0,1fr)]">
        <aside className="space-y-4">
          <div className="rounded-xl border bg-card p-4">
            <p className="mb-3 flex items-center gap-2 text-xs font-semibold">
              <FolderOpen className="size-4 text-primary" />
              文件夹
            </p>
            <Selection
              label="浏览位置"
              value={folder}
              onChange={(v) => {
                setFolder(v);
                setPage(1);
                setSelected([]);
              }}
              options={[
                { value: "all", label: "所有文件夹" },
                ...folderOptions,
              ]}
            />
            {folder && folder !== "all" && (
              <Button
                size="sm"
                variant="ghost"
                className="mt-2"
                onClick={() =>
                  setEditingFolder({
                    ...state.folders.find((f) => f.id === folder)!,
                  })
                }
              >
                管理文件夹
              </Button>
            )}
          </div>
          <div className="hidden rounded-xl border border-dashed p-4 text-xs leading-6 text-muted-foreground lg:block">
            <p className="font-semibold text-foreground">浏览器内存演示</p>
            <p>刷新将重置本地文件。单文件最多 20 MiB，总计 100 MiB。</p>
            <p className="mt-2">文档不解析，压缩包不解压。公开链接是示例。</p>
          </div>
        </aside>
        <section
          className="min-w-0 space-y-4"
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            void add(Array.from(e.dataTransfer.files));
          }}
        >
          <div className="flex flex-wrap items-end gap-3">
            <div className="min-w-0 flex-1">
              <Field label="搜索文件">
                <div className="relative">
                  <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
                  <Input
                    className="pl-9"
                    value={query}
                    placeholder="搜索文件名称"
                    onChange={(e) => {
                      setQuery(e.target.value);
                      setPage(1);
                    }}
                  />
                </div>
              </Field>
            </div>
            <div className="w-32">
              <Selection
                label="排序"
                value={sort}
                onChange={(v) => {
                  setSort(v);
                  setPage(1);
                }}
                options={[
                  { value: "name", label: "按名称" },
                  { value: "size", label: "按大小" },
                ]}
              />
            </div>
            <Button
              variant="outline"
              size="icon"
              aria-label="网格视图"
              aria-pressed={layout === "grid"}
              onClick={() => setLayout("grid")}
            >
              <LayoutGrid className="size-4" />
            </Button>
            <Button
              variant="outline"
              size="icon"
              aria-label="列表视图"
              aria-pressed={layout === "list"}
              onClick={() => setLayout("list")}
            >
              <List className="size-4" />
            </Button>
          </div>
          <div className="flex min-h-10 flex-wrap items-center gap-2 text-xs">
            <span className="mr-auto text-muted-foreground">
              可拖放文件到此区域 · 已选择 {selected.length} 项
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={!selected.length}
              onClick={() => {
                setTarget("");
                setMoving(true);
              }}
            >
              批量移动
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!selected.length || action.busy}
              onClick={async () => {
                if (
                  window.confirm(
                    "确定删除选中的文件吗？被引用的文件不会删除。",
                  ) &&
                  (await action.run(() => store.deleteAssets(selected)))
                )
                  setSelected([]);
              }}
            >
              批量删除
            </Button>
          </div>
          {!assets.length ? (
            <ModuleEmpty title="没有匹配的文件" />
          ) : (
            <div
              className={
                layout === "grid"
                  ? "grid grid-cols-2 gap-3 xl:grid-cols-3"
                  : "space-y-2"
              }
            >
              {assets.slice((page - 1) * 8, page * 8).map((a) => (
                <div
                  key={a.id}
                  className={`min-w-0 rounded-xl border bg-card ${layout === "grid" ? "p-3" : "flex flex-wrap items-center gap-3 p-3"}`}
                >
                  <div
                    className={`flex items-center gap-2 ${layout === "grid" ? "mb-3" : ""}`}
                  >
                    <input
                      aria-label={`选择 ${a.name}`}
                      type="checkbox"
                      checked={selected.includes(a.id)}
                      onChange={() => toggle(a.id)}
                    />
                    <Badge variant="secondary" className="text-[10px]">
                      {assetKinds[a.kind]}
                    </Badge>
                  </div>
                  <button
                    className={`min-w-0 text-left ${layout === "grid" ? "w-full" : "flex flex-1 items-center gap-3"}`}
                    onClick={() => {
                      setDetail(a.id);
                      setPreviewRevision(undefined);
                      setName(a.name);
                      setTarget(a.folder);
                    }}
                  >
                    <AssetPreview asset={a} compact={layout === "list"} />
                    <span className="block min-w-0">
                      <span className="mt-3 block truncate text-xs font-semibold">
                        {a.name}
                      </span>
                      <span className="mt-1 block text-[10px] text-muted-foreground">
                        {sizeLabel(a.size)} ·{" "}
                        {a.visibility === "public" ? "公开" : "私有"}
                      </span>
                    </span>
                  </button>
                  {a.status !== "ready" && (
                    <div className="mt-2 w-full text-xs">
                      <p role="status">
                        {
                          {
                            uploading: `模拟添加中 ${a.progress}%`,
                            failed: "添加失败",
                            cancelled: "已取消",
                          }[a.status]
                        }
                      </p>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          action.run(() =>
                            a.status === "uploading"
                              ? store.cancelUpload(a.id)
                              : store.retryUpload(a.id),
                          )
                        }
                      >
                        {a.status === "uploading" ? "取消添加" : "重试添加"}
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
          <ListPager total={assets.length} page={page} onChange={setPage} />
        </section>
      </div>
      <Modal
        title="文件详情"
        open={Boolean(file)}
        onClose={() => setDetail("")}
      >
        {file && (
          <div className="space-y-4">
            <AssetPreview asset={file} revision={previewRevision} />
            <Selection
              label="附件版本"
              value={String(previewRevision ?? file.revision)}
              onChange={(v) => setPreviewRevision(Number(v))}
              options={[...file.versions]
                .reverse()
                .map((v) => ({
                  value: String(v.revision),
                  label: `v${v.revision} · ${v.name} · ${sizeLabel(v.size)}`,
                }))}
            />
            <p className="text-xs leading-6 text-muted-foreground">
              替换创建新版本。文档、发布快照和历史引用已固定版本，被引用内容不会被覆盖。
            </p>
            <Field label="文件名称">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Selection
              label="所属文件夹"
              value={target}
              onChange={setTarget}
              options={folderOptions}
            />
            <div className="grid grid-cols-2 gap-2 rounded-lg bg-muted p-3 text-xs leading-6">
              <span>类型：{assetKinds[file.kind]}</span>
              <span>大小：{sizeLabel(file.size)}</span>
              <span>
                可见性：{file.visibility === "public" ? "公开" : "私有"}
              </span>
              <span>状态：{file.status}</span>
              <span>当前版本：v{file.revision}</span>
            </div>
            <div>
              <h3 className="text-xs font-semibold">引用位置</h3>
              <ul className="mt-2 space-y-1 text-xs text-muted-foreground">
                {store.references(file.id).map((r) => (
                  <li key={r}>{r}</li>
                ))}
                {!store.references(file.id).length && <li>暂无引用</li>}
              </ul>
            </div>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                disabled={action.busy}
                onClick={() =>
                  action.run(() =>
                    store.updateAssets([file.id], { name, folder: target }),
                  )
                }
              >
                保存文件信息
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={file.status === "uploading"}
                onClick={() => replacement.current?.click()}
              >
                添加新版本
              </Button>
              <input
                type="file"
                ref={replacement}
                className="hidden"
                aria-label="替换附件文件"
                onChange={(e) => {
                  const incoming = e.target.files?.[0];
                  if (incoming)
                    void action.run(
                      () => store.replaceFile(file.id, incoming),
                      "新附件版本已加入演示队列，旧版本保留。",
                    );
                  e.target.value = "";
                }}
              />
              <Button
                size="sm"
                variant="outline"
                disabled={action.busy || file.status !== "ready"}
                onClick={() => {
                  if (
                    window.confirm(
                      file.visibility === "private"
                        ? "明确将这个文件设为公开演示素材吗？"
                        : "将这个文件改为私有吗？",
                    )
                  )
                    void action.run(() =>
                      store.updateAssets([file.id], {
                        visibility:
                          file.visibility === "public" ? "private" : "public",
                      }),
                    );
                }}
              >
                {file.visibility === "public" ? "改为私有" : "设为公开"}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={action.busy}
                onClick={async () => {
                  if (
                    window.confirm("确定删除文件吗？") &&
                    (await action.run(() => store.deleteAssets([file.id])))
                  )
                    setDetail("");
                }}
              >
                删除文件
              </Button>
            </div>
            {file.visibility === "public" && (
              <div className="rounded-lg border p-3 text-xs">
                <p className="font-medium">公开链接示例 · 非真实图床</p>
                <code className="mt-2 block break-all">
                  https://files.example.invalid/{file.id}
                </code>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    action.run(
                      () =>
                        navigator.clipboard.writeText(
                          `https://files.example.invalid/${file.id}`,
                        ),
                      "已复制公开链接示例。",
                    )
                  }
                >
                  复制链接示例
                </Button>
              </div>
            )}
          </div>
        )}
      </Modal>
      <Modal
        title="批量移动文件"
        open={moving}
        onClose={() => setMoving(false)}
      >
        <Selection
          label="目标文件夹"
          value={target}
          onChange={setTarget}
          options={folderOptions}
        />
        {action.message && (
          <p role="status" className="text-sm">
            {action.message}
          </p>
        )}
        <Button
          disabled={action.busy}
          onClick={async () => {
            if (
              await action.run(() =>
                store.updateAssets(selected, { folder: target }),
              )
            ) {
              setMoving(false);
              setSelected([]);
            }
          }}
        >
          移动 {selected.length} 个文件
        </Button>
      </Modal>
      <Modal
        title="文件夹设置"
        open={Boolean(editingFolder)}
        onClose={() => setEditingFolder(null)}
      >
        {editingFolder && (
          <div className="space-y-4">
            <Field label="文件夹名称">
              <Input
                value={editingFolder.name}
                onChange={(e) =>
                  setEditingFolder({ ...editingFolder, name: e.target.value })
                }
              />
            </Field>
            <Selection
              label="父文件夹"
              value={editingFolder.parent}
              onChange={(v) =>
                setEditingFolder({ ...editingFolder, parent: v })
              }
              options={folderOptions}
            />
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
            <div className="flex gap-2">
              <Button
                disabled={action.busy}
                onClick={async () => {
                  if (await action.run(() => store.saveFolder(editingFolder)))
                    setEditingFolder(null);
                }}
              >
                保存文件夹
              </Button>
              {state.folders.some((f) => f.id === editingFolder.id) && (
                <Button
                  variant="outline"
                  disabled={action.busy}
                  onClick={async () => {
                    if (
                      window.confirm("确定删除文件夹吗？") &&
                      (await action.run(() =>
                        store.deleteFolder(editingFolder.id),
                      ))
                    ) {
                      setEditingFolder(null);
                      setFolder("all");
                    }
                  }}
                >
                  删除文件夹
                </Button>
              )}
            </div>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}
