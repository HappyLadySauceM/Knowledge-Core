"use client";
import dynamic from "next/dynamic";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  AlignLeft,
  ArrowLeft,
  Bold,
  Check,
  CloudOff,
  Code2,
  Columns2,
  Eye,
  Heading2,
  LoaderCircle,
  MessageSquarePlus,
  PanelRightClose,
  PanelRightOpen,
  Quote,
  Save,
  Send,
  Undo2,
  X,
} from "lucide-react";
import { useGuard, SafeLink } from "./providers";
import { useDemo } from "./prototype-context";
import { WorkspaceShell } from "./workspace-shell";
import { Markdown } from "./markdown";
import { ReviewPanel, HistoryPanel } from "./review-panel";
import { ScenarioState } from "./shared";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "./ui/tabs";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "./ui/sheet";
import {
  editorSchema,
  editorValues,
  toDraft,
  type EditorValues,
} from "@/lib/editor-schema";
import type { Document, Proposal } from "@/lib/demo/types";
import type { EditorHandle } from "./markdown-editor";
import { AssetPicker } from "./workspace/files";
import { TaskLauncher } from "./workspace/tasks";

const Editor = dynamic(() => import("./markdown-editor"), {
  ssr: false,
  loading: () => (
    <div className="p-8 text-sm text-muted-foreground">正在加载编辑器…</div>
  ),
});
function subscribeViewport(listener: () => void) {
  const media = window.matchMedia("(max-width: 1023px)");
  media.addEventListener("change", listener);
  return () => media.removeEventListener("change", listener);
}
const narrowViewport = () => window.matchMedia("(max-width: 1023px)").matches;
function subscribePanel(listener: () => void) {
  const media = window.matchMedia("(min-width: 1280px)");
  media.addEventListener("change", listener);
  return () => media.removeEventListener("change", listener);
}
const widePanel = () => window.matchMedia("(min-width: 1280px)").matches;

export function DocumentEditor({ id }: { id: string }) {
  const { state } = useDemo();
  return <DocumentEditorSession id={id} key={`${id}-${state.actorId}`} />;
}
function DocumentEditorSession({ id }: { id: string }) {
  const { store, state } = useDemo(),
    guard = useGuard();
  const form = useForm<EditorValues>({
    resolver: zodResolver(editorSchema),
    defaultValues: editorValues(),
  });
  const values = useWatch({ control: form.control }) as EditorValues;
  const [base, setBase] = useState<Document>(),
    [loading, setLoading] = useState(id !== "new"),
    [loadError, setLoadError] = useState("");
  const [mobilePanel, setMobilePanel] = useState(false);
  const [assetPicker, setAssetPicker] = useState(false);
  const wide = useSyncExternalStore(subscribePanel, widePanel, () => true);
  const [pending, setPending] = useState(false),
    [notice, setNotice] = useState<{ text: string; error: boolean } | null>(
      null,
    ),
    [mode, setMode] = useState<"edit" | "preview" | "split">("split"),
    [panel, setPanel] = useState(true);
  const mounted = useRef(false),
    busy = useRef(false),
    editor = useRef<EditorHandle>(null);
  const narrow = useSyncExternalStore(
    subscribeViewport,
    narrowViewport,
    () => false,
  );
  const effectiveMode = narrow && mode === "split" ? "edit" : mode;
  const serialized = JSON.stringify(values),
    savedValues = JSON.stringify(editorValues(base));
  const dirty = serialized !== savedValues;
  const latest = state.documents.find((d) => d.id === base?.id);
  const canPublish = Boolean(
    base &&
    (store.actor().role !== "member" || base.owner_id === state.actorId),
  );
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [dirty, guard]);
  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    const original = JSON.stringify(form.getValues());
    if (id !== "new")
      store
        .loadDocument(id, controller.signal)
        .then((document) => {
          if (!mounted.current || original !== JSON.stringify(form.getValues()))
            return;
          if (document) {
            setBase(document);
            form.reset(editorValues(document));
          } else setLoadError("这篇演示文档不存在，刷新会重置新增文档。");
          setLoading(false);
        })
        .catch((error) => {
          if (!controller.signal.aborted) {
            setLoadError(error.message);
            setLoading(false);
          }
        });
    return () => {
      mounted.current = false;
      controller.abort();
    };
  }, [id, store, form]);

  function show(text: string, error = false) {
    if (mounted.current) setNotice({ text, error });
  }
  // Commit the saved base without replacing edits made after the request began; the buffer remains the form's responsibility.
  // 提交已保存的基础版本，不替换请求发出后新增的编辑；缓冲始终由表单负责。
  function receive(saved: Document, captured: string) {
    if (!mounted.current) return;
    setBase(saved);
    if (JSON.stringify(form.getValues()) === captured)
      form.reset(editorValues(saved));
  }
  async function run(action: () => Promise<void>): Promise<boolean> {
    if (busy.current) return false;
    busy.current = true;
    setPending(true);
    setNotice(null);
    try {
      await action();
      return true;
    } catch (error) {
      show(
        error instanceof Error ? error.message : "操作失败，编辑内容仍保留。",
        true,
      );
      return false;
    } finally {
      busy.current = false;
      if (mounted.current) setPending(false);
    }
  }
  async function save() {
    await form.handleSubmit(
      async (valid) => {
        await run(async () => {
          const captured = JSON.stringify(form.getValues()),
            saved = await store.save(
              base?.id,
              toDraft(valid),
              base?.revision ?? 0,
            );
          receive(saved, captured);
          show(
            JSON.stringify(form.getValues()) !==
              JSON.stringify(editorValues(saved))
              ? "已保存。保存期间新增的修改仍保留，请再次保存。"
              : "草稿已保存，发布版本保持不变。",
          );
        });
      },
      () => {
        show("请检查标题、链接名称和文档属性。", true);
        if (wide) setPanel(true);
        else setMobilePanel(true);
      },
    )();
  }
  async function publish() {
    if (!base || dirty) return;
    await run(async () => {
      const captured = JSON.stringify(form.getValues());
      receive(await store.publish(base.id, base.revision), captured);
      show("已发布当前保存版本。新增编辑不会直接改变线上内容。");
    });
  }
  async function unpublish() {
    if (!base) return;
    await run(async () => {
      const captured = JSON.stringify(form.getValues());
      const wasDirty = dirty;
      const saved = await store.unpublish(base.id, base.version);
      setBase(saved);
      if (!wasDirty && JSON.stringify(form.getValues()) === captured)
        form.reset(editorValues(saved));
      show("已撤回公开发布，编辑内容和历史记录仍保留。");
    });
  }
  async function review(
    proposal: Proposal,
    action: "accept" | "reject",
    reason?: string,
  ) {
    if (!base) return false;
    if (
      action === "accept" &&
      dirty &&
      !window.confirm("接受提案将更新草稿，确定放弃未保存的编辑吗？")
    )
      return false;
    return run(async () => {
      const captured = JSON.stringify(form.getValues()),
        saved = await store.review(base.id, proposal.id, action, reason);
      if (action === "accept") receive(saved, captured);
      show(
        action === "accept"
          ? "提案已接受，已发布的版本保持不变。"
          : "提案已驳回，草稿保持不变。",
      );
    });
  }
  const controls = (
    <Tabs defaultValue="properties" className="gap-0">
      <TabsList className="m-4 grid grid-cols-3 bg-muted">
        <TabsTrigger value="properties" className="text-xs">
          属性
        </TabsTrigger>
        <TabsTrigger value="proposals" className="text-xs">
          提案
        </TabsTrigger>
        <TabsTrigger value="history" className="text-xs">
          历史
        </TabsTrigger>
      </TabsList>
      <TabsContent value="properties" className="space-y-5 p-5 pt-2">
        <div>
          <p className="text-xs font-semibold">文档属性</p>
          <p className="mt-2 text-[11px] leading-5 text-muted-foreground">
            属性与正文一起保存。草稿可见性不会自动发布文档。
          </p>
        </div>
        <label className="block space-y-2 text-xs font-medium">
          链接名称
          <Input
            {...form.register("slug")}
            aria-label="链接名称"
            placeholder="my-first-note"
            className="h-9 text-xs"
          />
          {form.formState.errors.slug && (
            <span role="alert" className="block text-[11px] text-destructive">
              {form.formState.errors.slug.message}
            </span>
          )}
        </label>
        <label className="block space-y-2 text-xs font-medium">
          分类
          <Input
            {...form.register("category")}
            aria-label="分类"
            placeholder="例如：产品思考"
            className="h-9 text-xs"
          />
        </label>
        <label className="block space-y-2 text-xs font-medium">
          标签
          <Input
            {...form.register("tags")}
            aria-label="标签"
            placeholder="用逗号分隔"
            className="h-9 text-xs"
          />
        </label>
        <label className="block space-y-2 text-xs font-medium">
          草稿可见性
          <select
            {...form.register("visibility")}
            aria-label="草稿可见性"
            className="h-9 w-full rounded-md border bg-card px-2 text-xs"
          >
            <option value="organization">组织成员</option>
            <option value="private">仅作者和管理员</option>
          </select>
        </label>
        <div className="rounded-lg bg-muted/70 p-3 text-[11px] leading-6 text-muted-foreground">
          {base ? (
            <>
              当前草稿 v{base.revision}
              <br />
              {base.published_revision
                ? `公开版本 v${base.published_revision}`
                : "尚未发布"}
              <br />
              并发版本 {base.version}
              <br />
              最近修改：
              {state.members.find(
                (m) => m.id === (base.edited_by ?? base.owner_id),
              )?.name ?? "历史成员"}{" "}
              ·{" "}
              {
                {
                  human: "用户编辑",
                  agent: "Agent 直接编辑",
                  proposal: "提案接受",
                  knowledge: "知识提炼与确认",
                }[base.edit_source ?? "human"]
              }
            </>
          ) : (
            "保存后生成第一个版本。"
          )}
        </div>
        <Button
          variant="outline"
          size="sm"
          className="w-full text-xs"
          disabled={!base || pending}
          onClick={() => {
            if (!base) return;
            form.handleSubmit(async (valid) => {
              await run(async () => {
                await store.propose(
                  base.id,
                  valid.title,
                  valid.body,
                  base.revision,
                );
                show("提案已提交，当前编辑内容保留，草稿保持不变。");
              });
            })();
          }}
        >
          <MessageSquarePlus className="size-3.5" />
          提交当前内容为提案
        </Button>
        {base?.published_revision ? (
          <Button
            variant="ghost"
            size="sm"
            className="w-full text-xs text-muted-foreground"
            disabled={pending || !canPublish}
            onClick={unpublish}
          >
            <Undo2 className="size-3.5" />
            撤回公开发布
          </Button>
        ) : null}
        {Object.entries(form.formState.errors)
          .filter(([key]) => !["slug", "title"].includes(key))
          .map(([key, error]) => (
            <p key={key} role="alert" className="text-[11px] text-destructive">
              {error.message}
            </p>
          ))}
      </TabsContent>
      <TabsContent value="proposals" className="p-5 pt-2">
        {base ? (
          <ReviewPanel document={base} pending={pending} onReview={review} />
        ) : (
          <p className="text-xs text-muted-foreground">
            先保存文档，再提交修改提案。
          </p>
        )}
      </TabsContent>
      <TabsContent value="history" className="p-5 pt-2">
        {base ? (
          <HistoryPanel document={base} />
        ) : (
          <p className="text-xs text-muted-foreground">
            保存后会在这里留下版本记录。
          </p>
        )}
      </TabsContent>
    </Tabs>
  );

  return (
    <WorkspaceShell>
      <main className="min-w-0">
        <div className="flex min-h-20 flex-wrap items-center justify-between gap-3 border-b bg-card px-4 py-4 sm:px-7">
          <div className="flex min-w-0 items-center gap-3">
            <Button asChild size="icon-sm" variant="ghost">
              <SafeLink href="/workspace/documents" aria-label="返回文档列表">
                <ArrowLeft className="size-4" />
              </SafeLink>
            </Button>
            <div>
              <h1 className="text-sm font-semibold">
                {id === "new" && !base ? "新建文档" : "编辑文档"}
              </h1>
              <p
                aria-live="polite"
                className="mt-1 flex items-center gap-1.5 text-[11px] text-muted-foreground"
              >
                {pending ? (
                  <>
                    <LoaderCircle className="size-3 animate-spin" />
                    正在保存操作…
                  </>
                ) : dirty ? (
                  <>
                    <CloudOff className="size-3" />
                    有未保存的修改
                  </>
                ) : base ? (
                  <>
                    <Check className="size-3" />
                    已保存 v{base.revision}
                  </>
                ) : (
                  "尚未保存"
                )}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={pending || loading}
              onClick={() => save()}
            >
              <Save className="size-3.5" />
              保存草稿
            </Button>
            <Button
              size="sm"
              disabled={pending || dirty || !base || loading || !canPublish}
              onClick={publish}
              title={
                !canPublish
                  ? "仅文档作者或管理员可发布"
                  : dirty
                    ? "请先保存修改"
                    : "发布当前已保存版本"
              }
            >
              <Send className="size-3.5" />
              发布
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={
                (wide ? panel : mobilePanel) ? "收起辅助面板" : "展开辅助面板"
              }
              onClick={() =>
                wide ? setPanel(!panel) : setMobilePanel(!mobilePanel)
              }
            >
              {(wide ? panel : mobilePanel) ? (
                <PanelRightClose className="size-4" />
              ) : (
                <PanelRightOpen className="size-4" />
              )}
            </Button>
          </div>
        </div>
        {base && latest && latest.revision !== base.revision && (
          <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-3 border-b bg-accent px-5 py-3 text-xs text-accent-foreground"
          >
            <span>
              文档已更新至 v{latest.revision}，当前编辑基于 v{base.revision}
              。编辑缓冲保持不变。
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={pending}
              onClick={() => {
                if (guard.canLeave())
                  void run(async () => {
                    const captured = JSON.stringify(form.getValues()),
                      fresh = await store.loadDocument(base.id);
                    if (!mounted.current || !fresh) return;
                    if (captured !== JSON.stringify(form.getValues())) {
                      show("新增输入已保留，未替换编辑缓冲。");
                      return;
                    }
                    setBase(fresh);
                    form.reset(editorValues(fresh));
                    show("已读取最新文档版本。");
                  });
              }}
            >
              读取最新版本
            </Button>
          </div>
        )}
        {notice && (
          <div
            role={notice.error ? "alert" : "status"}
            className={`flex items-start justify-between gap-3 border-b px-5 py-3 text-sm ${notice.error ? "bg-destructive/5 text-destructive" : "bg-accent text-accent-foreground"}`}
          >
            <span>{notice.text}</span>
            <button aria-label="关闭提示" onClick={() => setNotice(null)}>
              <X className="size-4" />
            </button>
          </div>
        )}
        {state.scenario === "forbidden" ? (
          <div className="p-7">
            <ScenarioState
              scenario="forbidden"
              onReset={() => store.setScenario("normal")}
            />
          </div>
        ) : loading || state.scenario === "loading" ? (
          <div className="p-7">
            <ScenarioState
              scenario="loading"
              onReset={() => store.setScenario("normal")}
            />
          </div>
        ) : loadError ? (
          <div role="alert" className="p-8">
            <p className="mb-4 text-sm text-destructive">{loadError}</p>
            <Button asChild variant="outline">
              <SafeLink href="/workspace/documents">返回文档列表</SafeLink>
            </Button>
          </div>
        ) : (
          <div
            className={`grid min-w-0 ${panel ? "xl:grid-cols-[minmax(0,1fr)_288px]" : ""}`}
          >
            <div className="min-w-0">
              <div className="border-b bg-card px-5 pt-6 sm:px-8">
                <input
                  {...form.register("title")}
                  aria-label="文档标题"
                  placeholder="给这篇文档一个标题…"
                  className="mb-4 w-full min-w-0 border-0 bg-transparent text-xl font-semibold leading-8 tracking-tight sm:text-2xl"
                />
                {form.formState.errors.title && (
                  <p role="alert" className="mb-3 text-xs text-destructive">
                    {form.formState.errors.title.message}
                  </p>
                )}
                <div className="flex flex-wrap items-center justify-between gap-3 pb-3">
                  <div className="flex gap-0.5">
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setAssetPicker(true)}
                    >
                      插入素材
                    </Button>
                    {base && (
                      <TaskLauncher
                        documentId={base.id}
                        disabled={dirty || pending}
                      />
                    )}
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label="插入标题"
                      onClick={() => editor.current?.insert("\n## ", "\n")}
                    >
                      <Heading2 className="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label="插入加粗"
                      onClick={() => editor.current?.insert("**", "**")}
                    >
                      <Bold className="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label="插入引用"
                      onClick={() => editor.current?.insert("\n> ", "\n")}
                    >
                      <Quote className="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label="插入代码"
                      onClick={() =>
                        editor.current?.insert("\n```\n", "\n```\n")
                      }
                    >
                      <Code2 className="size-3.5" />
                    </Button>
                  </div>
                  <div
                    className="flex items-center gap-1 rounded-md bg-muted p-0.5"
                    aria-label="编辑视图"
                  >
                    {[
                      ["edit", "编辑", AlignLeft],
                      ["preview", "预览", Eye],
                      ["split", "分屏", Columns2],
                    ].map(([value, label, Icon]) => {
                      const Component = Icon as typeof Eye;
                      return (
                        <Button
                          key={String(value)}
                          variant="ghost"
                          size="sm"
                          onClick={() => setMode(value as typeof mode)}
                          aria-pressed={effectiveMode === value}
                          className={`h-7 gap-1.5 px-2 text-[11px] ${effectiveMode === value ? "bg-card shadow-xs" : "text-muted-foreground"} ${value === "split" ? "hidden lg:inline-flex" : ""}`}
                        >
                          <Component className="size-3" />
                          {String(label)}
                        </Button>
                      );
                    })}
                  </div>
                </div>
              </div>
              <div
                className={`min-w-0 bg-card ${effectiveMode === "split" ? "grid grid-cols-2" : ""}`}
              >
                <div
                  className={`h-[calc(100dvh-245px)] min-h-[440px] min-w-0 overflow-hidden flex flex-col ${effectiveMode === "preview" ? "hidden" : ""}`}
                >
                  <div className="flex h-9 items-center justify-between border-b bg-muted/20 px-5 text-[10px] text-muted-foreground">
                    <span>MARKDOWN</span>
                    <span>Ctrl / ⌘ + S 保存</span>
                  </div>
                  <Editor
                    editorRef={editor}
                    value={values.body ?? ""}
                    onChange={(value) =>
                      form.setValue("body", value, { shouldDirty: true })
                    }
                    onSave={() => save()}
                  />
                </div>
                <div
                  role="region"
                  aria-label="Markdown 实时预览"
                  tabIndex={0}
                  className={`h-[calc(100dvh-245px)] min-h-[440px] min-w-0 overflow-y-auto ${effectiveMode === "edit" ? "hidden" : ""} ${effectiveMode === "split" ? "border-l" : ""}`}
                >
                  <div className="flex h-9 items-center border-b bg-muted/20 px-5 text-[10px] text-muted-foreground">
                    实时预览 · 未保存内容不会发布
                  </div>
                  <div className="min-h-[440px] px-5 py-5 sm:px-7">
                    <Markdown source={values.body ?? ""} />
                  </div>
                </div>
              </div>
              <footer className="flex items-center justify-between gap-3 border-t bg-card px-5 py-3 text-[10px] text-muted-foreground">
                <span>{[...(values.body ?? "")].length} 字符 · Markdown</span>
                <span className="flex items-center gap-1.5">
                  <CloudOff className="size-3" />
                  演示数据仅存在于本次浏览器会话
                </span>
              </footer>
            </div>
            {panel && (
              <aside className="hidden min-w-0 border-l bg-card xl:block">
                {controls}
              </aside>
            )}
          </div>
        )}
        <div className="xl:hidden">
          <Sheet
            open={mobilePanel && !wide && !loading && !loadError}
            onOpenChange={setMobilePanel}
          >
            <SheetContent
              className="w-[320px] max-w-[90vw] gap-0 p-0"
              side="right"
            >
              <SheetTitle className="px-5 pt-5 text-sm">
                文档辅助面板
              </SheetTitle>
              <SheetDescription className="px-5 text-xs">
                属性、修改提案与只读版本历史
              </SheetDescription>
              {controls}
            </SheetContent>
          </Sheet>
        </div>
      </main>
      <AssetPicker
        open={assetPicker}
        onClose={() => setAssetPicker(false)}
        onSelect={(a) => {
          const label = a.name.replace(/[[\]\\\n]/g, "");
          const insertion = `\n${a.kind === "image" ? "!" : ""}[${label}](asset:${a.id})\n`;
          if (editor.current && effectiveMode !== "preview")
            editor.current.insert(insertion, "");
          else
            form.setValue("body", (form.getValues("body") || "") + insertion, {
              shouldDirty: true,
            });
        }}
      />
    </WorkspaceShell>
  );
}
