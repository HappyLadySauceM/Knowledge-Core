"use client";
import { useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { FolderOpen, Plus, Upload, LayoutGrid, List } from "lucide-react";
import { SafeLink, useDemo, useGuard } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "../ui/dropdown-menu";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "../ui/sheet";
import { AssetPreview } from "./files";
import { FileViewer } from "./file-viewer";
import { TextAttachmentEditor } from "./text-attachment-editor";
import {
  Field,
  ListPager,
  Modal,
  ModuleEmpty,
  ModulePage,
  Selection,
  useAction,
} from "./common";
import { DirectoryTree, entryDragType } from "./directory-tree";
import { managedDirectory } from "@/lib/demo/directories";
import { assetKinds, sizeLabel } from "@/lib/demo/workspace-store";
import type { DragEvent } from "react";
import type { Asset, AssetKind, Folder } from "@/lib/demo/types";

export function DirectoryBrowser() {
  const { store, state } = useDemo(),
    guard = useGuard(),
    action = useAction(),
    params = useSearchParams();
  const [localFolder, setLocalFolder] = useState<string | null>(null),
    [drawer, setDrawer] = useState(false),
    [dragged, setDragged] = useState("");
  const desired = localFolder ?? params.get("folder") ?? "",
    folder = store.canViewFolder(desired) ? desired : "";
  const directories = state.folders.filter((f) => store.canViewFolder(f.id)),
    current = directories.find((f) => f.id === folder),
    system = managedDirectory(state.folders, folder);
  const [query, setQuery] = useState(""),
    [type, setType] = useState<AssetKind | "all">("all"),
    [sort, setSort] = useState("name"),
    [layout, setLayout] = useState("list"),
    [page, setPage] = useState(1);
  const [preview, setPreview] = useState(""),
    [editing, setEditing] = useState<Folder | null>(null),
    [manage, setManage] = useState<Asset | null>(null),
    [name, setName] = useState(""),
    [target, setTarget] = useState("");
  const [deleting, setDeleting] = useState<{
    assets: string[];
    folders: string[];
  } | null>(null);
  const [textEditor, setTextEditor] = useState<{
    id?: string;
    name: string;
    folder: string;
    token: number;
  } | null>(null);
  const upload = useRef<HTMLInputElement>(null),
    replacement = useRef<HTMLInputElement>(null);
  const managedAsset =
    manage &&
    state.assets.find((a) => a.id === manage.id && store.canReadAsset(a));
  const assets = state.assets.filter((a) => store.canReadAsset(a));
  const entries =
    state.scenario === "empty"
      ? []
      : [
          ...directories
            .filter((f) => f.parent === folder && f.name.includes(query))
            .map((f) => ({ folder: f, asset: null })),
          ...assets
            .filter(
              (a) =>
                a.folder === folder &&
                (type === "all" || a.kind === type) &&
                a.name.includes(query),
            )
            .sort((a, b) =>
              sort === "size" ? b.size - a.size : a.name.localeCompare(b.name),
            )
            .map((a) => ({ folder: null, asset: a })),
        ];
  const options = [
    { value: "", label: "根目录 /" },
    ...directories
      .filter((f) => !managedDirectory(state.folders, f.id))
      .map((f) => ({ value: f.id, label: store.directoryPath(f.id) })),
  ];
  const parts = directories
    .filter(
      (f) =>
        folder &&
        store.directoryPath(folder).startsWith(store.directoryPath(f.id)),
    )
    .sort(
      (a, b) =>
        store.directoryPath(a.id).length - store.directoryPath(b.id).length,
    );
  const run = current?.run
      ? state.runs.find((r) => r.id === current.run)
      : undefined,
    task = run && state.tasks.find((t) => t.id === run.taskId);
  const visiblePreview =
    preview === "closed" ? "" : preview || params.get("file") || "";
  function browse(id: string) {
    if (!guard.canLeave()) return;
    setLocalFolder(id);
    setDrawer(false);
    setPage(1);
    setQuery("");
    setType("all");
    setLayout(store.directoryPath(id).startsWith("/images/") ? "grid" : "list");
  }
  function manageFile(a: Asset) {
    setManage(a);
    setName(a.name);
    setTarget(a.folder);
  }
  function startDrag(id: string, e: DragEvent) {
    setDragged(id);
    e.dataTransfer.setData(entryDragType, JSON.stringify([id]));
    e.dataTransfer.effectAllowed = "move";
  }
  function canDrop(id: string) {
    try {
      if (!dragged) return !managedDirectory(state.folders, id);
      store.validateMove(
        state.assets.some((a) => a.id === dragged) ? [dragged] : [],
        state.folders.some((f) => f.id === dragged) ? [dragged] : [],
        id,
      );
      return true;
    } catch {
      return false;
    }
  }
  function drop(id: string, e: DragEvent) {
    e.preventDefault();
    e.stopPropagation();
    setDragged("");
    const payload = e.dataTransfer.getData(entryDragType);
    if (payload) {
      try {
        const ids: unknown = JSON.parse(payload);
        if (
          !Array.isArray(ids) ||
          ids.length !== 1 ||
          typeof ids[0] !== "string"
        )
          throw new Error();
        void action.run(
          () =>
            store.moveEntries(
              state.assets.some((a) => a.id === ids[0]) ? [ids[0]] : [],
              state.folders.some((f) => f.id === ids[0]) ? [ids[0]] : [],
              id,
            ),
          "已移动到目标目录。",
        );
      } catch {
        action.setMessage("无效拖拽数据。");
      }
    } else
      void action.run(() =>
        store.addFiles(Array.from(e.dataTransfer.files), id),
      );
  }
  const tree = (
    <DirectoryTree
      folders={directories}
      assets={assets}
      current={folder}
      onNavigate={browse}
      onFile={setPreview}
      onDrag={startDrag}
      onDragEnd={() => setDragged("")}
      onDrop={drop}
      canDrop={canDrop}
    />
  );
  const impact = deleting
    ? store.deletionImpact(deleting.assets, deleting.folders)
    : null;
  return (
    <ModulePage
      viewport
      title="文件管理"
      description="目录组织图片、文档附件与其他文件。知识库文档仍在文档工作区管理。"
      keepFailure={Boolean(textEditor || manage || editing)}
      message={action.message}
      actions={
        <>
          <Button
            size="sm"
            variant="outline"
            disabled={system}
            onClick={() =>
              setEditing({ id: crypto.randomUUID(), name: "", parent: folder })
            }
          >
            <Plus />
            新建文件夹
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={system}
            onClick={() =>
              setTextEditor({ name: "未命名.md", folder, token: 0 })
            }
          >
            新建文件
          </Button>
          <Button
            size="sm"
            disabled={system}
            onClick={() => upload.current?.click()}
          >
            <Upload />
            添加文件
          </Button>
          <input
            ref={upload}
            type="file"
            multiple
            className="hidden"
            aria-label="添加本地文件"
            onChange={(e) => {
              void action.run(() =>
                store.addFiles(Array.from(e.target.files ?? []), folder),
              );
              e.target.value = "";
            }}
          />
        </>
      }
    >
      <div className="flex-1 min-h-0 grid gap-4 lg:grid-cols-[240px_minmax(0,1fr)] xl:grid-cols-[280px_minmax(0,1fr)]">
        <aside className="hidden lg:flex min-h-0 flex-col rounded-xl border bg-card p-3">
          <h2 className="mb-3 flex shrink-0 gap-2 text-xs font-semibold">
            <FolderOpen className="size-4 text-primary" />
            文件目录
          </h2>
          <div className="flex-1 min-h-0">{tree}</div>
          {current && !current.kind && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setEditing({ ...current })}
            >
              管理文件夹
            </Button>
          )}
        </aside>
        <section className="min-h-0 min-w-0 flex flex-col gap-3">
          <Button
            size="sm"
            className="lg:hidden self-start"
            variant="outline"
            onClick={() => setDrawer(true)}
          >
            打开目录
          </Button>
          <nav
            aria-label="目录面包屑"
            className="shrink-0 flex flex-wrap gap-1 rounded-lg border bg-card p-2"
          >
            <Button size="sm" variant="ghost" onClick={() => browse("")}>
              根目录 /
            </Button>
            {parts.length > 3 && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label="查看全部祖先目录"
                  >
                    …
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent>
                  {parts.slice(0, -3).map((f) => (
                    <DropdownMenuItem key={f.id} onSelect={() => browse(f.id)}>
                      {store.directoryPath(f.id)}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            {parts.slice(-3).map((f) => (
              <Button
                key={f.id}
                size="sm"
                variant="ghost"
                title={store.directoryPath(f.id)}
                className="max-w-40 truncate"
                onClick={() => browse(f.id)}
              >
                {f.name} /
              </Button>
            ))}
          </nav>
          {desired && desired !== folder && (
            <p role="status">目录已清理、不存在或无权访问，已返回根目录。</p>
          )}
          <div className="shrink-0 flex flex-wrap gap-2">
            {(["all", "image", "document", "archive", "other"] as const).map(
              (t) => (
                <Button
                  key={t}
                  size="sm"
                  variant={type === t ? "secondary" : "outline"}
                  onClick={() => {
                    setType(t);
                    setPage(1);
                    setLayout(t === "image" ? "grid" : "list");
                  }}
                >
                  {t === "all" ? "全部文件" : assetKinds[t]}
                </Button>
              ),
            )}
          </div>
          <div className="shrink-0 flex flex-wrap items-end gap-2">
            <div className="min-w-24 flex-1">
              <Field label="搜索文件">
                <Input
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setPage(1);
                  }}
                  placeholder="搜索当前目录名称"
                />
              </Field>
            </div>
            <Selection
              label="排序"
              value={sort}
              onChange={setSort}
              options={[
                { value: "name", label: "按名称" },
                { value: "size", label: "按大小" },
              ]}
            />
            <Button
              size="icon"
              variant="outline"
              aria-label="网格视图"
              aria-pressed={layout === "grid"}
              onClick={() => setLayout("grid")}
            >
              <LayoutGrid />
            </Button>
            <Button
              size="icon"
              variant="outline"
              aria-label="列表视图"
              aria-pressed={layout === "list"}
              onClick={() => setLayout("list")}
            >
              <List />
            </Button>
          </div>
          <div className="flex-1 min-h-0 overflow-auto">
            {!entries.length && !run ? (
              <ModuleEmpty title="没有匹配的文件" />
            ) : (
              <div
                className={
                  layout === "grid"
                    ? "grid grid-cols-2 xl:grid-cols-3 gap-3"
                    : "space-y-2"
                }
              >
                {entries.slice((page - 1) * 8, page * 8).map((entry) =>
                  entry.folder ? (
                    <div
                      key={entry.folder.id}
                      className="flex items-center gap-2 rounded-xl border bg-card p-3"
                    >
                      <Button
                        className="flex-1 justify-start min-w-0"
                        variant="ghost"
                        onClick={() => browse(entry.folder!.id)}
                      >
                        <FolderOpen />
                        <span className="truncate">{entry.folder.name}</span>
                      </Button>
                      {!entry.folder.kind && (
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label="目录操作菜单"
                          onClick={() => setEditing({ ...entry.folder! })}
                        >
                          ⋯
                        </Button>
                      )}
                    </div>
                  ) : (
                    <div
                      key={entry.asset!.id}
                      className={
                        layout === "grid"
                          ? "rounded-xl border bg-card p-3"
                          : "flex flex-wrap items-center gap-3 rounded-xl border bg-card p-3"
                      }
                    >
                      <button
                        className="min-w-0 flex-1 text-left"
                        onClick={() => setPreview(entry.asset!.id)}
                      >
                        <AssetPreview
                          asset={entry.asset!}
                          compact={layout !== "grid"}
                        />
                        <span className="mt-2 block truncate text-xs font-semibold">
                          {entry.asset!.name}
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {sizeLabel(entry.asset!.size)} ·{" "}
                          {entry.asset!.visibility === "public"
                            ? "公开"
                            : "私有"}
                        </span>
                      </button>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            size="icon-xs"
                            variant="ghost"
                            aria-label="文件操作菜单"
                          >
                            ⋯
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent>
                          <DropdownMenuItem
                            onSelect={() => manageFile(entry.asset!)}
                          >
                            重命名或移动文件
                          </DropdownMenuItem>
                          <DropdownMenuItem
                            onSelect={() => manageFile(entry.asset!)}
                          >
                            覆盖文件或调整可见性
                          </DropdownMenuItem>
                          {/\.(txt|md)$/i.test(entry.asset!.name) && (
                            <DropdownMenuItem
                              onSelect={() =>
                                setTextEditor({
                                  id: entry.asset!.id,
                                  name: entry.asset!.name,
                                  folder: entry.asset!.folder,
                                  token: store.editToken(entry.asset!.id),
                                })
                              }
                            >
                              编辑文本附件
                            </DropdownMenuItem>
                          )}
                          <DropdownMenuItem
                            onSelect={() =>
                              setDeleting({
                                assets: [entry.asset!.id],
                                folders: [],
                              })
                            }
                          >
                            删除文件
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                      {entry.asset!.status !== "ready" && (
                        <div className="w-full text-xs">
                          <p>
                            {entry.asset!.status === "uploading"
                              ? "添加中 " + entry.asset!.progress + "%"
                              : "添加失败或已取消"}
                          </p>
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() =>
                              action.run(() =>
                                entry.asset!.status === "uploading"
                                  ? store.cancelUpload(entry.asset!.id)
                                  : store.retryUpload(entry.asset!.id),
                              )
                            }
                          >
                            {entry.asset!.status === "uploading"
                              ? "取消添加"
                              : "重试添加"}
                          </Button>
                        </div>
                      )}
                    </div>
                  ),
                )}
              </div>
            )}
            {run && task && store.canViewRunResult(task, run) && (
              <div className="space-y-3 rounded-lg border bg-card p-4 text-xs">
                <p>受控工作副本（只读）</p>
                <p>
                  {run.directory?.status === "exception"
                    ? "异常暂留"
                    : run.directory?.status === "retained"
                      ? "已保留"
                      : "运行中"}
                </p>
                {run.workspace.document && (
                  <details>
                    <summary>
                      documents/{run.workspace.document.id}.md · v{run.base}
                    </summary>
                    <pre className="whitespace-pre-wrap break-words">
                      {run.workspace.document.body}
                    </pre>
                  </details>
                )}
                {run.workspace.files.map((f) => (
                  <p key={f.id}>
                    attachments/{f.id}/{f.name}
                  </p>
                ))}
                {run.output?.attachments.map((a, i) => (
                  <div key={i}>
                    <p>{a.name} · 生成结果</p>
                    <pre>{a.text}</pre>
                  </div>
                ))}
                <SafeLink
                  href={"/workspace/ai/tasks?task=" + task.id}
                  className="text-primary underline"
                >
                  查看任务详情
                </SafeLink>
                {run.status !== "queued" && run.status !== "running" && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() =>
                      action.run(() => store.cleanRunDirectory(run.id))
                    }
                  >
                    手动清理工作目录
                  </Button>
                )}
              </div>
            )}
          </div>
          <div className="shrink-0">
            <ListPager total={entries.length} page={page} onChange={setPage} />
          </div>
        </section>
      </div>
      <Sheet open={drawer} onOpenChange={setDrawer}>
        <SheetContent side="left" className="flex flex-col">
          <SheetTitle>文件目录</SheetTitle>
          <SheetDescription>选择目录查看文件</SheetDescription>
          <div className="flex-1 min-h-0">{drawer && tree}</div>
        </SheetContent>
      </Sheet>
      {visiblePreview && (
        <FileViewer id={visiblePreview} onClose={() => setPreview("closed")} />
      )}
      {textEditor && (
        <TextAttachmentEditor
          entry={textEditor}
          onClose={() => setTextEditor(null)}
          onCreated={(_id, target) => {
            setLocalFolder(target);
            setPreview("");
          }}
        />
      )}
      <Modal
        title="管理文件"
        open={Boolean(manage)}
        onClose={() => setManage(null)}
      >
        {manage && managedAsset && (
          <div className="space-y-4">
            <Field label="文件名称">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Selection
              label="所属文件夹"
              value={target}
              onChange={setTarget}
              options={options}
            />
            {action.message && <p role="status">{action.message}</p>}
            <Button
              disabled={action.busy}
              onClick={() =>
                action.run(() =>
                  store.updateAssets([manage.id], { name, folder: target }),
                )
              }
            >
              保存文件信息
            </Button>
            <Button
              variant="outline"
              disabled={action.busy}
              onClick={() => replacement.current?.click()}
            >
              覆盖文件
            </Button>
            <input
              ref={replacement}
              type="file"
              className="hidden"
              aria-label="替换附件文件"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (file)
                  void action.run(
                    () => store.replaceFile(manage.id, file),
                    "文件已覆盖，引用显示最新内容。",
                  );
                e.target.value = "";
              }}
            />
            {action.busy && (
              <Button
                variant="outline"
                onClick={() => store.cancelReplacement(manage.id)}
              >
                取消覆盖
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() =>
                action.run(() =>
                  store.updateAssets([manage.id], {
                    visibility:
                      state.assets.find((a) => a.id === manage.id)
                        ?.visibility === "public"
                        ? "private"
                        : "public",
                  }),
                )
              }
            >
              {state.assets.find((a) => a.id === manage.id)?.visibility ===
              "public"
                ? "改为私有"
                : "明确公开"}
            </Button>
            <Button
              variant="outline"
              onClick={() => setDeleting({ assets: [manage.id], folders: [] })}
            >
              删除文件
            </Button>
          </div>
        )}
      </Modal>
      <Modal
        title="管理文件夹"
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
      >
        {editing && (
          <div className="space-y-4">
            <Field label="文件夹名称">
              <Input
                value={editing.name}
                onChange={(e) =>
                  setEditing({ ...editing, name: e.target.value })
                }
              />
            </Field>
            <Selection
              label="父文件夹"
              value={editing.parent}
              onChange={(parent) => setEditing({ ...editing, parent })}
              options={options}
            />
            {action.message && <p role="status">{action.message}</p>}
            <Button
              disabled={action.busy}
              onClick={async () => {
                if (await action.run(() => store.saveFolder(editing)))
                  setEditing(null);
              }}
            >
              保存文件夹
            </Button>
            {state.folders.some((f) => f.id === editing.id) && (
              <Button
                variant="outline"
                onClick={() =>
                  setDeleting({ assets: [], folders: [editing.id] })
                }
              >
                删除文件夹
              </Button>
            )}
          </div>
        )}
      </Modal>
      <Modal
        title="确认删除目录内容"
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        description="全量检查权限、引用和运行占用；失败时不部分删除。"
      >
        {deleting && impact && (
          <div className="space-y-3">
            <p>
              将删除 {impact.folders.length} 个目录、{impact.assets.length}{" "}
              个文件。
            </p>
            <ul>
              {impact.folders.map((f) => (
                <li key={f.id}>{store.directoryPath(f.id)}</li>
              ))}
              {impact.assets.map((a) => (
                <li key={a.id}>
                  {a.name} · {store.references(a.id).join("、")}
                </li>
              ))}
            </ul>
            {action.message && <p role="status">{action.message}</p>}
            <Button
              disabled={action.busy}
              onClick={async () => {
                if (
                  await action.run(() =>
                    store.deleteEntries(deleting.assets, deleting.folders),
                  )
                ) {
                  setDeleting(null);
                  setEditing(null);
                  setManage(null);
                  browse("");
                }
              }}
            >
              确认删除全部目标
            </Button>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}
