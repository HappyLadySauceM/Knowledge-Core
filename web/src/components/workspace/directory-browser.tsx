"use client";
import { useRef, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "next/navigation";
import {
  FileText,
  FolderOpen,
  LayoutGrid,
  List,
  Plus,
  Upload,
} from "lucide-react";
import { SafeLink, useDemo, useGuard } from "../providers";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Badge } from "../ui/badge";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "../ui/dropdown-menu";
import { AssetPreview } from "./files";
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
import type { CSSProperties, DragEvent } from "react";
import { managedDirectory } from "@/lib/demo/directories";
import { runStates } from "@/lib/demo/task-policy";
import { assetKinds, sizeLabel } from "@/lib/demo/workspace-store";
import type { AssetKind, Folder } from "@/lib/demo/types";

const widthKey = "kc-directory-width";
function readWidth() {
  try {
    return Math.min(
      360,
      Math.max(160, Number(localStorage.getItem(widthKey)) || 224),
    );
  } catch {
    return 224;
  }
}
function subscribeWidth(fn: () => void) {
  window.addEventListener("kc-directory-width", fn);
  window.addEventListener("storage", fn);
  return () => {
    window.removeEventListener("kc-directory-width", fn);
    window.removeEventListener("storage", fn);
  };
}
function saveWidth(width: number) {
  try {
    localStorage.setItem(widthKey, String(Math.min(360, Math.max(160, width))));
  } catch {
    // Storage may be disabled; resizing remains available for this page interaction.
    // 存储可能被禁用；本次页面交互仍可调整宽度。
  }
  window.dispatchEvent(new Event("kc-directory-width"));
}
export function DirectoryBrowser() {
  const { store, state } = useDemo(),
    guard = useGuard(),
    action = useAction(),
    params = useSearchParams();
  const [localFolder, setLocalFolder] = useState<string | null>(null);
  const desired = localFolder ?? params.get("folder") ?? "";
  const folder = store.canViewFolder(desired) ? desired : "";
  const persistedWidth = useSyncExternalStore(
    subscribeWidth,
    readWidth,
    () => 224,
  );
  const [temporaryWidth, setTemporaryWidth] = useState<number | null>(null);
  const width = temporaryWidth ?? persistedWidth;
  function resizeWidth(value: number) {
    setTemporaryWidth(Math.min(360, Math.max(160, value)));
    saveWidth(value);
  }
  const [pane, setPane] = useState<"directory" | "detail">("detail");
  const [collapsed, setCollapsed] = useState(false),
    [drawer, setDrawer] = useState(false),
    [dragged, setDragged] = useState<string[]>([]);
  const resizing = useRef<{ x: number; width: number } | null>(null);
  const current = state.folders.find((f) => f.id === folder);
  const system = managedDirectory(state.folders, folder);
  const [query, setQuery] = useState(""),
    [type, setType] = useState<AssetKind | "all">("all"),
    [sort, setSort] = useState("name"),
    [layout, setLayout] = useState("list"),
    [page, setPage] = useState(1),
    [selected, setSelected] = useState<string[]>([]);
  const [editing, setEditing] = useState<Folder | null>(null),
    [detail, setDetail] = useState(""),
    [name, setName] = useState(""),
    [target, setTarget] = useState(""),
    [moving, setMoving] = useState(false),
    [revision, setRevision] = useState<number>();
  const [deleting, setDeleting] = useState<{
    assets: string[];
    folders: string[];
  } | null>(null);
  const [textEditor, setTextEditor] = useState<{
    id?: string;
    name: string;
    folder: string;
    revision: number;
  } | null>(null);
  const upload = useRef<HTMLInputElement>(null),
    replacement = useRef<HTMLInputElement>(null);
  const directories = state.folders.filter((f) => store.canViewFolder(f.id));
  const childFolders =
    state.scenario === "empty"
      ? []
      : directories.filter(
          (f) =>
            f.parent === folder &&
            f.name.toLowerCase().includes(query.toLowerCase()),
        );
  const assets =
    state.scenario === "empty"
      ? []
      : state.assets
          .filter(
            (a) =>
              a.folder === folder &&
              store.canReadAsset(a) &&
              (type === "all" || type === a.kind) &&
              a.name.toLowerCase().includes(query.toLowerCase()),
          )
          .sort((a, b) =>
            sort === "size" ? b.size - a.size : a.name.localeCompare(b.name),
          );
  const entries = [
    ...childFolders.map((f) => ({ folder: f, asset: null })),
    ...assets.map((a) => ({ folder: null, asset: a })),
  ];
  const options = [
    { value: "", label: "根目录 /" },
    ...directories
      .filter((f) => !managedDirectory(state.folders, f.id))
      .map((f) => ({ value: f.id, label: store.directoryPath(f.id) })),
  ];
  const shownRevision =
    revision ?? (Number(params.get("version")) || undefined);
  const file = state.assets.find(
    (a) => a.id === (detail || params.get("file")) && store.canReadAsset(a),
  );
  const run = current?.run
    ? state.runs.find((r) => r.id === current.run)
    : undefined;
  const task = run && state.tasks.find((t) => t.id === run.taskId);
  const canSeeRun = Boolean(run && task && store.canViewRunResult(task, run));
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
  function browse(id: string) {
    if (!guard.canLeave()) return;
    setLocalFolder(id);
    setPage(1);
    setSelected([]);
    setQuery("");
    setType("all");
    setLayout(store.directoryPath(id).startsWith("/images/") ? "grid" : "list");
  }
  function toggle(id: string) {
    setSelected((old) =>
      old.includes(id) ? old.filter((v) => v !== id) : [...old, id],
    );
  }
  function split(ids: string[]) {
    return {
      assets: ids.filter((id) => state.assets.some((a) => a.id === id)),
      folders: ids.filter((id) => state.folders.some((f) => f.id === id)),
    };
  }
  async function add(files: File[]) {
    await action.run(
      () => store.addFiles(files, folder),
      "已加入内存演示队列。根目录上传按类型归入默认目录。",
    );
  }
  function startDrag(id: string, e: DragEvent) {
    const ids = selected.includes(id) ? selected : [id];
    setDragged(ids);
    e.dataTransfer.setData(entryDragType, JSON.stringify(ids));
    e.dataTransfer.effectAllowed = "move";
  }
  function canDrop(id: string) {
    try {
      if (!dragged.length) return !managedDirectory(state.folders, id);
      const ids = split(dragged);
      store.validateMove(ids.assets, ids.folders, id);
      return true;
    } catch {
      return false;
    }
  }
  function drop(id: string, e: DragEvent) {
    e.preventDefault();
    e.stopPropagation();
    const payload = e.dataTransfer.getData(entryDragType);
    setDragged([]);
    if (payload) {
      try {
        const ids: unknown = JSON.parse(payload);
        if (
          !Array.isArray(ids) ||
          ids.length > 50 ||
          !ids.every((id) => typeof id === "string")
        )
          throw new Error("无效拖拽数据。");
        const targets = split(ids);
        void action.run(
          () => store.moveEntries(targets.assets, targets.folders, id),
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
  return (
    <ModulePage
      keepFailure={Boolean(textEditor)}
      title="文件管理"
      description="目录组织图片、文档附件与其他文件。Agent 每次执行使用独立工作目录，知识库文档仍在文档工作区管理。"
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
            <Plus className="size-4" />
            新建文件夹
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={system}
            onClick={() =>
              setTextEditor({ name: "新建文件.md", folder, revision: 0 })
            }
          >
            <FileText className="size-4" />
            新建文件
          </Button>
          <Button
            size="sm"
            disabled={system}
            onClick={() => upload.current?.click()}
          >
            <Upload className="size-4" />
            添加文件
          </Button>
          <input
            type="file"
            multiple
            className="hidden"
            ref={upload}
            aria-label="本地文件选择"
            onChange={(e) => {
              void add(Array.from(e.target.files ?? []));
              e.target.value = "";
            }}
          />
        </>
      }
    >
      <div
        className="relative grid min-h-[calc(100dvh-230px)] gap-4 transition-[grid-template-columns] duration-300 motion-reduce:transition-none lg:grid-cols-[var(--file-columns)]"
        style={
          {
            "--file-columns":
              pane === "directory"
                ? "minmax(0,1fr) 44px"
                : (collapsed ? "44px" : Math.min(width, 360) + "px") +
                  " minmax(0,1fr)",
          } as CSSProperties
        }
      >
        <aside
          className="relative min-w-0 space-y-4"
          onClickCapture={(e) => {
            if (!(e.target as HTMLElement).closest('[role="separator"]'))
              setPane("directory");
          }}
        >
          <Button
            size="sm"
            variant="outline"
            className="hidden lg:inline-flex"
            aria-label={collapsed ? "展开目录侧栏" : "收起目录侧栏"}
            onClick={(e) => {
              e.stopPropagation();
              setCollapsed(!collapsed);
              setPane("detail");
            }}
          >
            {collapsed ? "›" : "收起目录"}
          </Button>
          <Button
            size="sm"
            variant="outline"
            className="lg:hidden"
            aria-expanded={drawer}
            onClick={() => setDrawer(!drawer)}
          >
            {drawer ? "收起目录" : "打开目录"}
          </Button>
          <div className={collapsed ? "hidden" : ""}>
            <div className="rounded-xl border bg-card p-3">
              <button
                onClick={() => setPane("directory")}
                className="mb-3 flex items-center gap-2 text-xs font-semibold"
              >
                <FolderOpen className="size-4 text-primary" />
                文件目录
              </button>
              <div className="hidden lg:block">
                <DirectoryTree
                  folders={directories}
                  assets={state.assets.filter((a) => store.canReadAsset(a))}
                  selected={selected}
                  onSelect={toggle}
                  onFile={(id) => {
                    setPane("detail");
                    setDetail(id);
                  }}
                  onDragEnd={() => setDragged([])}
                  current={folder}
                  onNavigate={browse}
                  onDrag={startDrag}
                  onDrop={drop}
                  canDrop={canDrop}
                />
              </div>
              <div className={drawer ? "lg:hidden" : "hidden"}>
                <Selection
                  label="浏览位置"
                  value={folder}
                  onChange={browse}
                  options={[
                    { value: "", label: "根目录 /" },
                    ...directories.map((f) => ({
                      value: f.id,
                      label: store.directoryPath(f.id),
                    })),
                  ]}
                />
              </div>
              {current && !current.kind && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="mt-2"
                  onClick={() => setEditing({ ...current })}
                >
                  管理文件夹
                </Button>
              )}
            </div>
            <div className="hidden lg:block rounded-xl border border-dashed p-4 text-xs leading-6 text-muted-foreground">
              <p className="font-semibold text-foreground">浏览器内存演示</p>
              <p>刷新重置。单文件 20 MiB，总计 100 MiB；文本编辑最多 1 MiB。</p>
              <p>PDF / Office 不解析，压缩包不解压。沙箱不执行真实命令。</p>
            </div>
          </div>
          {!collapsed && pane === "detail" && (
            <div
              role="separator"
              aria-label="调整目录侧栏宽度"
              aria-orientation="vertical"
              aria-valuemin={160}
              aria-valuemax={360}
              aria-valuenow={width}
              tabIndex={0}
              className="absolute -right-3 top-10 bottom-0 hidden lg:block w-2 cursor-col-resize touch-none rounded focus-visible:ring-2 focus-visible:ring-primary hover:bg-primary/20"
              onPointerDown={(e) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                resizing.current = { x: e.clientX, width };
              }}
              onPointerMove={(e) => {
                if (resizing.current)
                  resizeWidth(
                    resizing.current.width + e.clientX - resizing.current.x,
                  );
              }}
              onPointerUp={() => {
                resizing.current = null;
              }}
              onPointerCancel={() => {
                resizing.current = null;
              }}
              onKeyDown={(e) => {
                if (
                  ["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)
                ) {
                  e.preventDefault();
                  resizeWidth(
                    e.key === "Home"
                      ? 160
                      : e.key === "End"
                        ? 360
                        : width + (e.key === "ArrowRight" ? 16 : -16),
                  );
                }
              }}
            />
          )}
        </aside>
        <section className="min-w-0" onClickCapture={() => setPane("detail")}>
          <Button
            variant="outline"
            size="sm"
            aria-expanded={pane === "detail"}
            aria-label="文件详细内容"
            className={
              pane === "directory"
                ? "hidden lg:flex h-48 w-full [writing-mode:vertical-rl]"
                : "mb-4"
            }
            onClick={() => setPane("detail")}
          >
            文件详细内容
          </Button>
          <div
            className={`${pane === "directory" ? "lg:hidden" : ""} space-y-4`}
          >
            {desired && desired !== folder && (
              <p role="status" className="rounded-lg border p-3 text-sm">
                目录已清理、不存在或无权访问，已返回根目录。
              </p>
            )}
            <nav
              aria-label="目录面包屑"
              className="flex flex-wrap gap-1 items-center rounded-lg border bg-card p-2"
            >
              <Button size="sm" variant="ghost" onClick={() => browse("")}>
                根目录
              </Button>
              {parts.map((f) => (
                <span key={f.id} className="flex min-w-0 items-center text-xs">
                  /
                  <Button
                    size="sm"
                    variant="ghost"
                    className="max-w-44 truncate"
                    title={f.name}
                    onClick={() => browse(f.id)}
                  >
                    {f.name}
                  </Button>
                </span>
              ))}
            </nav>
            {system && (
              <div className="rounded-lg border bg-card p-4 text-xs space-y-3">
                <p>系统管理的工作目录 · 只读浏览</p>
                {run && task && canSeeRun && (
                  <>
                    <code className="block break-all">
                      {run.directory?.path}
                    </code>
                    <p>
                      执行状态：{runStates[run.status]} · {run.logs.at(-1)}
                    </p>
                    <p>
                      {run.directory?.retain ? "保留目录" : "执行后清理"} ·{" "}
                      {
                        {
                          active: "运行中",
                          retained: "已保留",
                          exception: "异常暂留",
                          cleaned: "已清理",
                        }[run.directory?.status ?? "active"]
                      }
                    </p>
                    <SafeLink
                      href={`/workspace/ai/tasks?task=${task.id}`}
                      className="text-primary underline"
                    >
                      查看任务详情
                    </SafeLink>
                    {!["queued", "running"].includes(run.status) && (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          if (
                            window.confirm(
                              "清理工作目录？源文件和执行结果仍保留。",
                            )
                          )
                            void action.run(() =>
                              store.cleanRunDirectory(run.id),
                            );
                        }}
                      >
                        清理工作目录
                      </Button>
                    )}
                  </>
                )}
              </div>
            )}
            <div className="flex flex-wrap gap-2">
              {[["all", "全部文件"], ...Object.entries(assetKinds)].map(
                ([value, label]) => (
                  <Button
                    key={value}
                    size="sm"
                    variant={type === value ? "secondary" : "outline"}
                    aria-pressed={type === value}
                    onClick={() => {
                      setType(value as typeof type);
                      setLayout(value === "image" ? "grid" : "list");
                      setPage(1);
                      setSelected([]);
                    }}
                  >
                    {label}
                  </Button>
                ),
              )}
            </div>
            <div className="flex flex-wrap items-end gap-3">
              <div className="min-w-0 flex-1">
                <Field label="搜索文件">
                  <Input
                    placeholder="搜索当前目录名称"
                    value={query}
                    onChange={(e) => {
                      setQuery(e.target.value);
                      setPage(1);
                    }}
                  />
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
                size="icon"
                variant="outline"
                aria-label="网格视图"
                aria-pressed={layout === "grid"}
                onClick={() => setLayout("grid")}
              >
                <LayoutGrid className="size-4" />
              </Button>
              <Button
                size="icon"
                variant="outline"
                aria-label="列表视图"
                aria-pressed={layout === "list"}
                onClick={() => setLayout("list")}
              >
                <List className="size-4" />
              </Button>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <span className="mr-auto text-muted-foreground">
                {system ? "执行目录不可直接修改" : "拖拽操作位于左侧目录树"} ·
                已选择 {selected.length} 项
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={!selected.length || system}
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
                disabled={!selected.length || system}
                onClick={() => setDeleting(split(selected))}
              >
                批量删除
              </Button>
            </div>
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
                {entries.slice((page - 1) * 8, page * 8).map((entry) => {
                  if (entry.folder) {
                    const f = entry.folder;
                    return (
                      <div
                        key={f.id}
                        className="flex min-w-0 items-center gap-3 rounded-xl border bg-card p-3"
                      >
                        {!f.kind && (
                          <input
                            type="checkbox"
                            aria-label={`选择 ${f.name}`}
                            checked={selected.includes(f.id)}
                            onChange={() => toggle(f.id)}
                          />
                        )}
                        {!f.kind && (
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <Button
                                variant="ghost"
                                size="icon-xs"
                                aria-label="目录操作菜单"
                                title={f.name}
                              >
                                ⋯
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent>
                              <DropdownMenuItem
                                onSelect={() => setEditing({ ...f })}
                              >
                                重命名或移动目录
                              </DropdownMenuItem>
                              <DropdownMenuItem
                                onSelect={() =>
                                  setDeleting({ assets: [], folders: [f.id] })
                                }
                              >
                                删除目录
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        )}
                        <button
                          className="flex min-w-0 flex-1 items-center gap-3 text-left"
                          onClick={() => browse(f.id)}
                        >
                          <FolderOpen className="size-8 shrink-0 text-primary" />
                          <span className="truncate text-sm font-medium">
                            {f.name}
                          </span>
                        </button>
                        {!f.kind && (
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => setEditing({ ...f })}
                          >
                            设置
                          </Button>
                        )}
                      </div>
                    );
                  }
                  const a = entry.asset!;
                  return (
                    <div
                      key={a.id}
                      className={`rounded-xl border bg-card p-3 min-w-0 ${layout === "grid" ? "" : "flex flex-wrap items-center gap-3"}`}
                    >
                      <div
                        className={`flex items-center gap-2 ${layout === "grid" ? "mb-3" : ""}`}
                      >
                        <input
                          type="checkbox"
                          aria-label={`选择 ${a.name}`}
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
                          setRevision(undefined);
                          setName(a.name);
                          setTarget(a.folder);
                        }}
                      >
                        <AssetPreview asset={a} compact={layout === "list"} />
                        <span className="block min-w-0">
                          <span className="mt-2 block truncate text-xs font-semibold">
                            {a.name}
                          </span>
                          <span className="mt-1 block text-[10px] text-muted-foreground">
                            {sizeLabel(a.size)} · v{a.revision} ·{" "}
                            {a.visibility === "public" ? "公开" : "私有"}
                          </span>
                        </span>
                      </button>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-xs"
                            aria-label="文件操作菜单"
                            title={a.name}
                          >
                            ⋯
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent>
                          <DropdownMenuItem
                            onSelect={() => {
                              setDetail(a.id);
                              setName(a.name);
                              setTarget(a.folder);
                              setRevision(undefined);
                            }}
                          >
                            重命名或移动文件
                          </DropdownMenuItem>
                          <DropdownMenuItem
                            onSelect={() =>
                              setDeleting({ assets: [a.id], folders: [] })
                            }
                          >
                            删除文件
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                      {a.status !== "ready" && (
                        <div className="w-full text-xs">
                          <p role="status">
                            {a.status === "uploading"
                              ? `模拟添加中 ${a.progress}%`
                              : a.status === "failed"
                                ? "添加失败"
                                : "已取消"}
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
                  );
                })}
                {run && task && canSeeRun && (
                  <div className="col-span-full space-y-3 rounded-lg border bg-card p-4 text-xs">
                    <p className="font-semibold">受控工作副本（只读）</p>
                    {run.workspace.document && (
                      <details>
                        <summary className="cursor-pointer break-all">
                          documents/{run.workspace.document.id}.md · v{run.base}
                        </summary>
                        <pre className="mt-2 max-h-80 overflow-auto whitespace-pre-wrap break-words">
                          {run.workspace.document.body}
                        </pre>
                      </details>
                    )}
                    {run.workspace.files.map((f) => (
                      <p key={f.id} className="break-all">
                        attachments/{f.id}/v{f.revision}/{f.name}
                      </p>
                    ))}
                    {run.output?.attachments.map((a, i) => (
                      <div key={i} className="rounded-lg border p-3">
                        <p>{a.name} · 生成结果</p>
                        <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-words">
                          {a.text}
                        </pre>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={Boolean(a.imported)}
                          onClick={() =>
                            action.run(() =>
                              store.importRunAttachment(run.id, i),
                            )
                          }
                        >
                          {a.imported ? "已导入" : "导入附件"}
                        </Button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
            <ListPager total={entries.length} page={page} onChange={setPage} />
          </div>
        </section>
      </div>
      <Modal
        open={Boolean(file)}
        title="文件详情"
        onClose={() => setDetail("closed")}
      >
        {file && (
          <div className="space-y-4">
            <AssetPreview asset={file} revision={shownRevision} />
            <Selection
              label="附件版本"
              value={String(shownRevision ?? file.revision)}
              onChange={(v) => setRevision(Number(v))}
              options={[...file.versions].reverse().map((v) => ({
                value: String(v.revision),
                label: `v${v.revision} · ${v.name} · ${sizeLabel(v.size)}`,
              }))}
            />
            <p className="text-xs text-muted-foreground">
              替换创建新版本，发布与历史引用保持固定。当前版本：v{file.revision}
            </p>
            <Field label="站点引用链接">
              <Input
                readOnly
                value={`${typeof window === "undefined" ? "" : window.location.origin}/workspace/files?file=${encodeURIComponent(file.id)}&version=${shownRevision ?? file.revision}&folder=${encodeURIComponent(file.folder)}`}
              />
            </Field>
            <Field label="文件名称">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Selection
              label="所属文件夹"
              value={target}
              onChange={setTarget}
              options={options}
            />
            <p className="text-xs">
              类型：{assetKinds[file.kind]} · {sizeLabel(file.size)} · 可见性：
              {file.visibility === "public" ? "公开" : "私有"}
            </p>
            <div className="text-xs space-y-1">
              <p className="font-semibold">引用位置</p>
              {store.references(file.id).map((r) => (
                <p key={r}>{r}</p>
              ))}
              {!store.references(file.id).length && <p>暂无引用</p>}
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
              {/\.(txt|md)$/i.test(file.name) && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setTextEditor({
                      id: file.id,
                      name: file.name,
                      folder: file.folder,
                      revision: file.revision,
                    });
                    setDetail("");
                  }}
                >
                  编辑文本附件
                </Button>
              )}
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
                className="hidden"
                ref={replacement}
                aria-label="替换附件文件"
                onChange={(e) => {
                  const incoming = e.target.files?.[0];
                  if (incoming)
                    void action.run(() => store.replaceFile(file.id, incoming));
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
                        ? "明确公开这个演示文件？"
                        : "将文件改为私有？",
                    )
                  )
                    void action.run(() =>
                      store.updateAssets([file.id], {
                        visibility:
                          file.visibility === "private" ? "public" : "private",
                      }),
                    );
                }}
              >
                {file.visibility === "public" ? "改为私有" : "设为公开"}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() => setDeleting({ assets: [file.id], folders: [] })}
              >
                删除文件
              </Button>
            </div>
            {file.visibility === "public" && (
              <div className="rounded-lg border p-3 text-xs">
                <p>公开链接示例 · 非真实图床</p>
                <code className="block break-all">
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
        open={moving}
        title="批量移动文件和目录"
        onClose={() => setMoving(false)}
      >
        <Selection
          label="目标文件夹"
          value={target}
          onChange={setTarget}
          options={options}
        />
        {action.message && <p role="status">{action.message}</p>}
        <Button
          disabled={action.busy}
          onClick={async () => {
            const ids = split(selected);
            if (
              await action.run(() =>
                store.moveEntries(ids.assets, ids.folders, target),
              )
            ) {
              setMoving(false);
              setSelected([]);
            }
          }}
        >
          移动 {selected.length} 项
        </Button>
      </Modal>
      <Modal
        open={Boolean(editing)}
        title="文件夹设置"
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
            <div className="flex flex-wrap gap-2">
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
                  disabled={action.busy}
                  onClick={() =>
                    setDeleting({ assets: [], folders: [editing.id] })
                  }
                >
                  删除文件夹
                </Button>
              )}
            </div>
          </div>
        )}
      </Modal>
      <Modal
        open={Boolean(deleting)}
        title="确认删除目录内容"
        description="全量检查权限、引用和运行占用；失败时不部分删除。"
        onClose={() => setDeleting(null)}
      >
        {deleting &&
          (() => {
            const impact = store.deletionImpact(
              deleting.assets,
              deleting.folders,
            );
            return (
              <div className="space-y-3">
                <p>
                  将删除 {impact.folders.length} 个目录、{impact.assets.length}{" "}
                  个文件。
                </p>
                <ul className="max-h-64 overflow-auto text-xs space-y-2">
                  {impact.folders.map((f) => (
                    <li key={f.id}>
                      {store.directoryPath(f.id)}
                      {f.kind ? " · 系统保护" : ""}
                    </li>
                  ))}
                  {impact.assets.map((a) => (
                    <li key={a.id}>
                      {a.name}
                      {store.references(a.id).length
                        ? ` · 引用：${store.references(a.id).join("、")}`
                        : ""}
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
                      setDetail("");
                      setSelected([]);
                    }
                  }}
                >
                  确认删除全部目标
                </Button>
              </div>
            );
          })()}
      </Modal>
      {textEditor && (
        <TextAttachmentEditor
          key={textEditor.id ?? "new"}
          entry={textEditor}
          onClose={() => setTextEditor(null)}
          onCreated={(_id, target) => {
            setLocalFolder(target);
          }}
        />
      )}
    </ModulePage>
  );
}
