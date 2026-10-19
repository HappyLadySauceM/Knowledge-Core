"use client";
import { useRef, useState } from "react";
import Image from "next/image";
import {
  Archive,
  File,
  FileText,
  ImageIcon,
  Plus,
  Upload,
  List,
  LayoutGrid,
} from "lucide-react";
import { useGuard } from "../providers";
import { useDemo } from "../prototype-context";
import { Input } from "../ui/input";
import { assetKinds, sizeLabel } from "@/lib/demo/workspace-store";
import { useSearchParams } from "next/navigation";
import { Button } from "../ui/button";
import { FileViewer } from "./file-viewer";
import { TextAttachmentEditor } from "./text-attachment-editor";
import type { Asset } from "@/lib/demo/types";
import {
  Field,
  Modal,
  ModuleEmpty,
  ModulePage,
  Selection,
  ListPager,
  useAction,
} from "./common";

export function AssetPreview({
  asset,
  compact = false,
}: {
  asset: Asset;
  compact?: boolean;
}) {
  const version = asset.status === "ready" ? asset : undefined;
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
  const [kind, setKind] = useState("all");
  const files = state.assets.filter(
    (a) =>
      a.status === "ready" &&
      store.canReadAsset(a) &&
      (kind === "all" || a.kind === kind) &&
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
          ? "仅显示可公开的图片；私有素材须先在附件库中明确公开。"
          : "仅显示当前演示身份可访问的就绪文件。"
      }
    >
      <Field label="搜索素材">
        <Input value={query} onChange={(e) => setQuery(e.target.value)} />
      </Field>
      <Selection
        label="素材类型"
        value={kind}
        onChange={setKind}
        options={[
          { value: "all", label: "全部类型" },
          ...Object.entries(assetKinds).map(([value, label]) => ({
            value,
            label,
          })),
        ]}
      />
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
  const { state, store } = useDemo(),
    action = useAction(),
    guard = useGuard(),
    params = useSearchParams();
  const [query, setQuery] = useState(""),
    [kind, setKind] = useState("all"),
    [visibility, setVisibility] = useState("all"),
    [layout, setLayout] = useState("list"),
    [page, setPage] = useState(1);
  const [preview, setPreview] = useState<string | null>(null),
    [manage, setManage] = useState(""),
    [name, setName] = useState("");
  const [editor, setEditor] = useState<{
    id?: string;
    name: string;
    token: number;
  } | null>(null);
  const [replacing, setReplacing] = useState(false);
  const upload = useRef<HTMLInputElement>(null),
    replacement = useRef<HTMLInputElement>(null);
  const assets =
    state.scenario === "empty"
      ? []
      : state.assets.filter(
          (a) =>
            store.canReadAsset(a) &&
            a.name.toLocaleLowerCase().includes(query.toLocaleLowerCase()) &&
            (kind === "all" || a.kind === kind) &&
            (visibility === "all" || a.visibility === visibility),
        );
  const currentPage = Math.min(page, Math.max(1, Math.ceil(assets.length / 8)));
  const target = state.assets.find(
    (a) => a.id === manage && store.canReadAsset(a),
  );
  const viewing = preview ?? params.get("file") ?? "";
  function openManager(asset: Asset) {
    setManage(asset.id);
    setName(asset.name);
    action.setMessage("");
  }
  function editable(asset: Asset) {
    const actor = state.members.find((m) => m.id === state.actorId)!;
    return actor.role !== "member" || asset.owner === actor.id;
  }
  return (
    <ModulePage
      title="附件库"
      description="统一管理图片与文档附件。搜索和筛选找到素材，稳定引用始终读取最新内容。"
      viewport
      keepFailure={Boolean(editor || manage)}
      message={action.message}
      actions={
        <>
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              if (guard.canLeave()) setEditor({ name: "新附件.md", token: 0 });
            }}
          >
            <Plus className="size-4" />
            新建文本附件
          </Button>
          <Button size="sm" onClick={() => upload.current?.click()}>
            <Upload className="size-4" />
            上传附件
          </Button>
        </>
      }
    >
      <input
        ref={upload}
        type="file"
        multiple
        className="hidden"
        aria-label="上传附件文件"
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          e.target.value = "";
          void action.run(() => store.addFiles(files), "已加入附件上传流程。");
        }}
      />
      <input
        ref={replacement}
        type="file"
        className="hidden"
        aria-label="选择覆盖文件"
        onChange={async (e) => {
          const file = e.target.files?.[0],
            id = manage;
          e.target.value = "";
          if (!file) return;
          setReplacing(true);
          await action.run(
            () => store.replaceFile(id, file),
            "文件已覆盖，引用显示最新内容。",
          );
          setReplacing(false);
        }}
      />
      <div className="grid shrink-0 gap-3 sm:grid-cols-[minmax(0,1fr)_160px_160px_auto]">
        <Field label="搜索附件">
          <Input
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setPage(1);
            }}
            placeholder="按名称搜索"
          />
        </Field>
        <Selection
          label="附件类型"
          value={kind}
          onChange={(v) => {
            setKind(v);
            setPage(1);
          }}
          options={[
            { value: "all", label: "全部类型" },
            ...Object.entries(assetKinds).map(([value, label]) => ({
              value,
              label,
            })),
          ]}
        />
        <Selection
          label="可见性"
          value={visibility}
          onChange={(v) => {
            setVisibility(v);
            setPage(1);
          }}
          options={[
            { value: "all", label: "全部可见性" },
            { value: "public", label: "公开" },
            { value: "private", label: "私有" },
          ]}
        />
        <div className="flex items-end gap-1">
          <Button
            size="sm"
            variant={layout === "list" ? "default" : "outline"}
            aria-label="列表视图"
            onClick={() => setLayout("list")}
          >
            <List className="size-4" />
          </Button>
          <Button
            size="sm"
            variant={layout === "grid" ? "default" : "outline"}
            aria-label="网格视图"
            onClick={() => setLayout("grid")}
          >
            <LayoutGrid className="size-4" />
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto rounded-xl border bg-card p-3">
        {!assets.length ? (
          <ModuleEmpty title="没有匹配的附件" />
        ) : (
          <div
            className={
              layout === "grid"
                ? "grid gap-3 sm:grid-cols-2 xl:grid-cols-3"
                : "space-y-2"
            }
          >
            {assets.slice((currentPage - 1) * 8, currentPage * 8).map((a) => (
              <article
                key={a.id}
                data-asset-id={a.id}
                className={`min-w-0 rounded-lg border p-3 ${layout === "list" ? "flex flex-wrap items-center gap-3" : "space-y-3"}`}
              >
                <button
                  className={
                    layout === "list"
                      ? "flex min-w-0 flex-1 items-center gap-3 text-left"
                      : "block w-full text-left"
                  }
                  onClick={() => setPreview(a.id)}
                  aria-label={`预览 ${a.name}`}
                >
                  <AssetPreview asset={a} compact={layout === "list"} />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium" title={a.name}>
                      {a.name}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {assetKinds[a.kind]} · {sizeLabel(a.size)} ·{" "}
                      {a.visibility === "public" ? "公开" : "私有"}
                    </p>
                    {a.sourceConversation && (
                      <p className="mt-1 text-xs text-muted-foreground">
                        来源：
                        {state.conversations.find(
                          (c) => c.id === a.sourceConversation,
                        )?.name ?? "群聊"}
                      </p>
                    )}
                    {a.status !== "ready" && (
                      <p className="mt-1 text-xs">
                        {
                          {
                            uploading: `上传中 ${a.progress}%`,
                            failed: "上传失败",
                            cancelled: "上传已取消",
                          }[a.status]
                        }
                      </p>
                    )}
                  </div>
                </button>
                <div className="flex flex-wrap gap-2">
                  {a.status === "ready" && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!editable(a)}
                      onClick={() => openManager(a)}
                    >
                      管理附件
                    </Button>
                  )}
                  {a.status === "ready" && /\.(txt|md)$/i.test(a.name) && (
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={!editable(a)}
                      onClick={() => {
                        if (guard.canLeave())
                          setEditor({
                            id: a.id,
                            name: a.name,
                            token: store.editToken(a.id),
                          });
                      }}
                    >
                      编辑文本附件
                    </Button>
                  )}
                  {a.status === "uploading" && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => action.run(() => store.cancelUpload(a.id))}
                    >
                      取消添加
                    </Button>
                  )}
                  {["failed", "cancelled"].includes(a.status) && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => action.run(() => store.retryUpload(a.id))}
                    >
                      重试添加
                    </Button>
                  )}
                </div>
              </article>
            ))}
          </div>
        )}
      </div>
      <ListPager total={assets.length} page={currentPage} onChange={setPage} />
      {viewing && <FileViewer id={viewing} onClose={() => setPreview("")} />}
      {editor && (
        <TextAttachmentEditor
          key={editor.id ?? "new"}
          entry={editor}
          onClose={() => setEditor(null)}
          onCreated={() => action.setMessage("文本附件已创建。")}
        />
      )}
      <Modal
        open={Boolean(manage)}
        title="管理附件"
        description="覆盖更新全部引用的最新内容；删除前检查引用。"
        onClose={() => {
          if (!replacing) setManage("");
        }}
      >
        {target ? (
          <div className="space-y-4">
            <Field label="附件名称">
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Button
              size="sm"
              disabled={action.busy || replacing}
              onClick={() =>
                action.run(
                  () => store.updateAssets([target.id], { name }),
                  "名称已更新，引用保持有效。",
                )
              }
            >
              保存名称
            </Button>
            <section className="space-y-2 border-t pt-3">
              <p className="text-sm font-medium">
                可见性：{target.visibility === "public" ? "公开" : "私有"}
              </p>
              <Button
                size="sm"
                variant="outline"
                disabled={action.busy || replacing}
                onClick={() =>
                  action.run(
                    () =>
                      store.updateAssets([target.id], {
                        visibility:
                          target.visibility === "public" ? "private" : "public",
                      }),
                    "可见性已更新。",
                  )
                }
              >
                {target.visibility === "public" ? "设为私有" : "明确公开"}
              </Button>
            </section>
            <section className="space-y-2 border-t pt-3">
              <p className="text-sm font-medium">覆盖最新内容</p>
              <p className="text-xs text-muted-foreground">
                {target.visibility === "public"
                  ? "覆盖会更新公开页面中使用的此附件。"
                  : "覆盖后全部引用读取最新内容。"}
              </p>
              <Button
                size="sm"
                variant="outline"
                disabled={replacing || action.busy}
                onClick={() => replacement.current?.click()}
              >
                覆盖文件
              </Button>
              {replacing && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    action.run(() => store.cancelReplacement(target.id))
                  }
                >
                  取消覆盖
                </Button>
              )}
            </section>
            <section className="space-y-2 border-t pt-3">
              <p className="text-sm font-medium">引用位置</p>
              {store.references(target.id).map((r) => (
                <p key={r} className="text-xs">
                  {r}
                </p>
              ))}
              {!store.references(target.id).length && (
                <p className="text-xs text-muted-foreground">暂无引用</p>
              )}
              <Button
                size="sm"
                variant="outline"
                disabled={action.busy || replacing}
                onClick={async () => {
                  if (window.confirm(`删除 ${target.name}？`)) {
                    if (
                      await action.run(
                        () => store.deleteAssets([target.id]),
                        "附件已删除。",
                      )
                    )
                      setManage("");
                  }
                }}
              >
                删除附件
              </Button>
            </section>
            {action.message && (
              <p role="status" className="text-sm">
                {action.message}
              </p>
            )}
          </div>
        ) : (
          <p>附件不存在或无权访问。</p>
        )}
      </Modal>
    </ModulePage>
  );
}
