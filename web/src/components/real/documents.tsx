"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import dynamic from "next/dynamic";
import { api, APIError, message, organizationPath } from "@/lib/api/client";
import { useOrganization } from "@/lib/api/queries";
import type { Article, Draft, Proposal } from "@/lib/api/types";
import { SafeLink, useGuard } from "../providers";
import { Button } from "../ui/button";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
  CardFooter,
} from "../ui/card";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../ui/sheet";
import { Markdown } from "../markdown";
import { AssetPicker } from "./files";
import type { EditorHandle } from "../markdown-editor";
const Editor = dynamic(() => import("../markdown-editor"), { ssr: false });
const Diff = dynamic(() => import("../merge-view"), { ssr: false });
const blank: Draft = {
  title: "",
  slug: "",
  body: "",
  category: "",
  tags: [],
  visibility: "private",
};
const draftOf = (article: Article): Draft => ({
  title: article.title,
  slug: article.slug,
  body: article.body,
  category: article.category,
  tags: article.tags || [],
  visibility: article.visibility,
});
const fieldClass = "mt-1 w-full rounded border bg-background p-2";

export function Documents() {
  const { organization, user } = useOrganization(),
    [offset, setOffset] = useState(0);
  const [filters, setFilters] = useState({
      q: "",
      category: "",
      tag: "",
      status: "",
    }),
    [applied, setApplied] = useState(filters);
  const query = useQuery({
    queryKey: ["articles", user.data?.id, organization?.id, applied, offset],
    enabled: !!organization,
    queryFn: ({ signal }) =>
      api<Article[]>(
        `${organizationPath(organization!.id)}/articles?${new URLSearchParams({ ...applied, offset: String(offset), limit: "50" })}`,
        { signal },
      ),
  });
  function search(event: FormEvent) {
    event.preventDefault();
    setOffset(0);
    setApplied({ ...filters });
  }
  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">文档工作区</h1>
          <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
            整理草稿、审核提案，再将确认的版本发布到知识库。
          </p>
        </div>
        <Button asChild>
          <SafeLink href="/workspace/documents/new">新建文档</SafeLink>
        </Button>
      </div>
      <Card>
        <CardHeader>
          <div>
            <CardTitle>文档目录</CardTitle>
            <CardDescription>
              按标题、分类、标签和发布状态查找。
            </CardDescription>
          </div>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={search}
            className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5"
          >
            {(
              [
                ["q", "搜索标题或正文"],
                ["category", "分类"],
                ["tag", "标签"],
              ] as const
            ).map(([key, label]) => (
              <label key={key}>
                {label}
                <input
                  className={fieldClass}
                  value={filters[key]}
                  onChange={(e) =>
                    setFilters({ ...filters, [key]: e.target.value })
                  }
                />
              </label>
            ))}
            <label>
              发布状态
              <select
                className={fieldClass}
                value={filters.status}
                onChange={(e) =>
                  setFilters({ ...filters, status: e.target.value })
                }
              >
                <option value="">全部</option>
                <option value="draft">未发布</option>
                <option value="published">已发布</option>
              </select>
            </label>
            <Button className="self-end">查询</Button>
          </form>
        </CardContent>
        {query.isPending ? (
          <p role="status">正在读取文档…</p>
        ) : query.error ? (
          <p role="alert">{message(query.error)}</p>
        ) : (
          <>
            <ul className="divide-y border-t">
              {query.data?.map((article) => (
                <li
                  key={article.id}
                  className="min-w-0 p-5 transition-colors hover:bg-muted/40 sm:p-6"
                >
                  <SafeLink
                    href={`/workspace/documents/${article.id}`}
                    className="break-words text-lg font-medium leading-relaxed hover:text-primary hover:underline underline-offset-4"
                  >
                    {article.title}
                  </SafeLink>
                  <p className="mt-1 text-sm text-muted-foreground">
                    草稿 v{article.revision} ·{" "}
                    {article.published_revision
                      ? `公开 v${article.published_revision}`
                      : "未发布"}{" "}
                    · {article.category || "未分类"} · 编辑者{" "}
                    {article.editor_id || "历史未知"}
                    {article.editor_agent_id &&
                      ` · Agent ${article.editor_agent_id}`}
                  </p>
                </li>
              ))}
            </ul>
            {!query.data?.length && (
              <div className="rounded-xl border border-dashed bg-card px-6 py-12 text-center">
                <p className="font-medium">暂无符合条件的文档。</p>
                <p className="mt-2 text-sm text-muted-foreground">
                  可以调整筛选条件，或创建一篇新文档。
                </p>
              </div>
            )}
            <CardFooter>
              <Button
                variant="outline"
                disabled={offset === 0}
                onClick={() => setOffset(Math.max(0, offset - 50))}
              >
                上一页
              </Button>
              <Button
                variant="outline"
                disabled={(query.data?.length || 0) < 50}
                onClick={() => setOffset(offset + 50)}
              >
                下一页
              </Button>
            </CardFooter>
          </>
        )}
      </Card>
    </section>
  );
}
export function Document({ id }: { id: string }) {
  const { organization, user } = useOrganization();
  const query = useQuery({
    queryKey: ["article", user.data?.id, organization?.id, id],
    enabled: !!organization && id !== "new",
    queryFn: ({ signal }) =>
      api<Article>(
        `${organizationPath(organization!.id)}/articles/${encodeURIComponent(id)}`,
        { signal },
      ),
  });
  if (!organization) return null;
  if (id !== "new" && query.isPending)
    return <p role="status">正在读取文档…</p>;
  if (id !== "new" && query.error)
    return <p role="alert">{message(query.error)}</p>;
  return (
    <DocumentForm
      key={`${organization.id}/${id}`}
      organizationID={organization.id}
      article={query.data}
      serverRefresh={async () => (await query.refetch()).data}
      canPublish={
        organization.role !== "member" || user.data?.id === query.data?.owner_id
      }
    />
  );
}
function DocumentForm({
  organizationID,
  article,
  serverRefresh,
  canPublish,
}: {
  organizationID: string;
  article?: Article;
  serverRefresh: () => Promise<Article | undefined>;
  canPublish: boolean;
}) {
  const [base, setBase] = useState(article),
    [draft, setDraft] = useState<Draft>(article ? draftOf(article) : blank);
  const [tagText, setTagText] = useState((article?.tags || []).join(", ")),
    [error, setError] = useState(""),
    [status, setStatus] = useState(""),
    [pending, setPending] = useState(false),
    [conflict, setConflict] = useState(false),
    [pickingAsset, setPickingAsset] = useState(false),
    [panel, setPanel] = useState<"metadata" | "history" | null>(null),
    [viewMode, setViewMode] = useState<"edit" | "split" | "preview">("edit");
  const guard = useGuard(),
    client = useQueryClient(),
    router = useRouter(),
    editor = useRef<EditorHandle>(null);
  const dirty =
    JSON.stringify({ ...draft, tags: tagText }) !==
    JSON.stringify({
      ...(base ? draftOf(base) : blank),
      tags: (base?.tags || []).join(", "),
    });
  const path =
    organizationPath(organizationID) +
    "/articles" +
    (base ? `/${base.id}` : "");
  useEffect(() => {
    guard.setDirty(dirty);
    return () => guard.setDirty(false);
  }, [dirty, guard]);
  function adopt(value: Article) {
    setBase(value);
    setDraft(draftOf(value));
    setTagText((value.tags || []).join(", "));
    setConflict(false);
    guard.setDirty(false);
  }
  async function execute(work: () => Promise<void>) {
    if (pending) return;
    setPending(true);
    setError("");
    setStatus("");
    try {
      await work();
    } catch (e) {
      setError(message(e));
      if (e instanceof APIError && e.status === 409) {
        setConflict(true);
        await serverRefresh();
      }
    } finally {
      setPending(false);
    }
  }
  function save(proposal = false) {
    void execute(async () => {
      if (new TextEncoder().encode(draft.body).length > 512 * 1024)
        throw new Error("正文最多 512 KiB，请精简后保存");
      const value = {
        ...draft,
        tags: tagText
          .split(/[,，]/)
          .map((v) => v.trim())
          .filter(Boolean),
      };
      if (proposal && base) {
        await api<Proposal>(path + "/proposals", {
          method: "POST",
          body: {
            title: value.title,
            body: value.body,
            category: value.category,
            tags: value.tags,
            base_revision: base.revision,
          },
        });
        setStatus("提案已提交，未改变草稿或公开内容。");
        await client.invalidateQueries({ queryKey: ["proposals"] });
        return;
      }
      const saved = await api<Article>(path, {
        method: base ? "PATCH" : "POST",
        body: { ...value, expected_revision: base?.revision },
      });
      adopt(saved);
      await client.invalidateQueries({ queryKey: ["articles"] });
      await client.invalidateQueries({ queryKey: ["revisions"] });
      if (!base) router.replace(`/workspace/documents/${saved.id}`);
      else {
        await serverRefresh();
        setStatus("草稿已保存，公开快照未改变。");
      }
    });
  }
  return (
    <section className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">
          {base ? "编辑文档" : "新建文档"}
        </h1>
        <SafeLink href="/workspace/documents">返回列表</SafeLink>
      </div>
      {base && (
        <p className="text-sm">
          当前基础 v{base.revision} · 公开{" "}
          {base.published_revision ? `v${base.published_revision}` : "未发布"} ·
          编辑者 {base.editor_id || "历史未知"}
          {base.editor_agent_id &&
            ` · Agent ${base.editor_agent_id}（按上述人类委托）`}
        </p>
      )}
      {error && !panel && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      {status && !panel && <p role="status">{status}</p>}
      {conflict && article && (
        <div className="space-y-3 rounded border p-4">
          <h2 className="font-semibold">
            服务器当前 v{article.revision}，本地修改已保留
          </h2>
          <p>
            服务器标题：{article.title} · 分类：{article.category} · 标签：
            {(article.tags || []).join(", ")}
          </p>
          <Diff before={article.body} after={draft.body} />
          <Button
            variant="outline"
            onClick={() => {
              if (window.confirm("丢弃本地修改并载入服务器版本？"))
                adopt(article);
            }}
          >
            丢弃本地修改并重新载入
          </Button>
          <Button
            variant="outline"
            onClick={() => {
              setBase(article);
              setConflict(false);
              setStatus("已更新基础版本；请人工合并后保存，不会自动覆盖。");
            }}
          >
            保留本地内容并以当前版为基础
          </Button>
        </div>
      )}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
        className="space-y-4"
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <label>
            标题
            <input
              className={fieldClass}
              required
              maxLength={200}
              value={draft.title}
              onChange={(e) => setDraft({ ...draft, title: e.target.value })}
            />
          </label>
          <label>
            永久链接标识
            <input
              className={fieldClass}
              required
              maxLength={100}
              value={draft.slug}
              onChange={(e) => setDraft({ ...draft, slug: e.target.value })}
            />
          </label>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-muted/20 p-3">
          <div
            className="flex flex-wrap gap-2"
            role="group"
            aria-label="正文工具栏"
          >
            <Button
              type="button"
              variant="ghost"
              onClick={() => editor.current?.insert("**", "**")}
              disabled={viewMode === "preview"}
            >
              加粗
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => editor.current?.insert("\n## ")}
              disabled={viewMode === "preview"}
            >
              标题
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => editor.current?.insert("[", "](https://)")}
              disabled={viewMode === "preview"}
            >
              链接
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => setPickingAsset(true)}
            >
              插入附件
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => setPanel("metadata")}
            >
              文档属性
            </Button>
            {base && (
              <Button
                type="button"
                variant="outline"
                onClick={() => setPanel("history")}
              >
                历史与提案
              </Button>
            )}
          </div>
          <div className="flex gap-1" role="group" aria-label="编辑视图">
            <Button
              type="button"
              variant={viewMode === "edit" ? "secondary" : "ghost"}
              aria-pressed={viewMode === "edit"}
              onClick={() => setViewMode("edit")}
            >
              编辑
            </Button>
            <Button
              type="button"
              className="hidden xl:inline-flex"
              variant={viewMode === "split" ? "secondary" : "ghost"}
              aria-pressed={viewMode === "split"}
              onClick={() => setViewMode("split")}
            >
              并排
            </Button>
            <Button
              type="button"
              variant={viewMode === "preview" ? "secondary" : "ghost"}
              aria-pressed={viewMode === "preview"}
              onClick={() => setViewMode("preview")}
            >
              预览
            </Button>
          </div>
        </div>
        {pickingAsset && (
          <AssetPicker
            organization={organizationID}
            onClose={() => setPickingAsset(false)}
            onPick={(a) => {
              setDraft((value) => ({
                ...value,
                body:
                  value.body +
                  `\n${a.kind === "image" ? "!" : ""}[${a.name.replaceAll("[", "").replaceAll("]", "")}](asset:${a.id})\n`,
              }));
              setPickingAsset(false);
            }}
          />
        )}
        <div
          className={`grid h-[min(55dvh,620px)] min-h-[320px] gap-4 ${viewMode === "split" ? "xl:grid-cols-2" : "grid-cols-1"}`}
        >
          <div
            className={`min-h-0 min-w-0 overflow-hidden rounded-md border bg-card ${viewMode === "preview" ? "hidden" : "flex flex-col"}`}
          >
            <Editor
              value={draft.body}
              onChange={(body) => setDraft((value) => ({ ...value, body }))}
              onSave={() => save()}
              editorRef={editor}
            />
          </div>
          <div
            role="region"
            aria-label="草稿预览"
            className={`min-h-0 min-w-0 overflow-auto rounded-md border bg-card p-5 sm:p-8 ${viewMode === "edit" ? "hidden" : viewMode === "split" ? "hidden xl:block" : "block"}`}
          >
            <h2 className="mb-5 text-sm font-medium text-muted-foreground">
              草稿预览 · 尚未发布
            </h2>
            <Markdown source={draft.body} organizationID={organizationID} />
          </div>
        </div>
        <div className="sticky bottom-0 z-10 flex flex-wrap items-center gap-3 rounded-md border bg-card/95 p-4 backdrop-blur-sm">
          <Button disabled={pending || conflict}>
            {pending ? "正在处理…" : "保存草稿"}
          </Button>
          {base && (
            <Button
              type="button"
              variant="outline"
              disabled={pending || conflict}
              onClick={() => save(true)}
            >
              提交为提案
            </Button>
          )}
          {base && canPublish && (
            <>
              <Button
                type="button"
                disabled={pending || dirty || conflict}
                onClick={() =>
                  void execute(async () => {
                    await api(path + "/publish", {
                      method: "POST",
                      body: { expected_revision: base.revision },
                    });
                    const current = await serverRefresh();
                    if (current) adopt(current);
                    setStatus("已发布保存的版本。");
                  })
                }
              >
                发布已保存版本
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={pending || dirty || !base.published_revision}
                onClick={() =>
                  void execute(async () => {
                    await api(path + "/unpublish", {
                      method: "POST",
                      body: { expected_version: base.version },
                    });
                    const current = await serverRefresh();
                    if (current) adopt(current);
                    setStatus("已撤回公开发布。");
                  })
                }
              >
                撤回发布
              </Button>
              <Button
                type="button"
                variant="destructive"
                disabled={pending}
                onClick={() => {
                  if (window.confirm("永久删除文档和历史？"))
                    void execute(async () => {
                      await api(path, {
                        method: "DELETE",
                        body: { expected_version: base.version },
                      });
                      guard.setDirty(false);
                      await client.invalidateQueries({
                        queryKey: ["articles"],
                      });
                      router.replace("/workspace/documents");
                    });
                }}
              >
                删除文档
              </Button>
            </>
          )}
        </div>
      </form>
      <Sheet
        open={panel === "metadata"}
        onOpenChange={(open) => {
          if (!open) setPanel(null);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
          <SheetHeader className="p-6">
            <SheetTitle>文档属性</SheetTitle>
            <SheetDescription>
              更改保留在当前本地稿中；保存草稿或提交提案后才生效。公开版本不会随之改变。
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-6 px-6 pb-8">
            {error && <p role="alert">{error}</p>}
            {status && <p role="status">{status}</p>}
            <label className="block">
              分类
              <input
                className={fieldClass}
                value={draft.category}
                onChange={(e) =>
                  setDraft({ ...draft, category: e.target.value })
                }
              />
            </label>
            <label className="block">
              标签（逗号分隔）
              <input
                className={fieldClass}
                value={tagText}
                onChange={(e) => setTagText(e.target.value)}
              />
            </label>
            <label className="block">
              可见范围
              <select
                className={fieldClass}
                value={draft.visibility}
                onChange={(e) =>
                  setDraft({
                    ...draft,
                    visibility: e.target.value as Draft["visibility"],
                  })
                }
              >
                <option value="private">作者与管理员</option>
                <option value="organization">组织成员</option>
              </select>
            </label>
            <p className="text-sm leading-relaxed text-muted-foreground">
              群来源和原资源权限仍会进一步限制可读范围；这里的选择不授予额外权限。
            </p>
            <Button onClick={() => setPanel(null)}>返回编辑</Button>
          </div>
        </SheetContent>
      </Sheet>
      <Sheet
        open={panel === "history"}
        onOpenChange={(open) => {
          if (!open) setPanel(null);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
          <SheetHeader className="p-6">
            <SheetTitle>历史与提案</SheetTitle>
            <SheetDescription>
              历史为不可变版本；载入只修改本地稿，保存才创建新版本。审核不会自动覆盖未保存的本地输入。
            </SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-8">
            {error && (
              <p role="alert" className="mb-4 text-destructive">
                {error}
              </p>
            )}
            {status && (
              <p role="status" className="mb-4">
                {status}
              </p>
            )}
            {conflict && (
              <p className="mb-4 text-sm">
                请关闭面板，回到编辑区检查服务器差异和本地稿。
              </p>
            )}
            {base && (
              <ReviewHistory
                organizationID={organizationID}
                article={article || base}
                busy={pending}
                execute={execute}
                reload={async () => {
                  const current = await serverRefresh();
                  if (current && !dirty) adopt(current);
                }}
                restore={(revision) => {
                  if (guard.canLeave()) {
                    setPanel(null);
                    setDraft(draftOf(revision));
                    setTagText((revision.tags || []).join(", "));
                    setStatus(
                      `已将历史 v${revision.revision} 载入本地，保存会创建新版本。`,
                    );
                  }
                }}
              />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function ReviewHistory({
  organizationID,
  article,
  execute,
  reload,
  restore,
  busy,
}: {
  organizationID: string;
  article: Article;
  execute: (work: () => Promise<void>) => Promise<void>;
  reload: () => Promise<void>;
  restore: (revision: Article) => void;
  busy: boolean;
}) {
  const { user } = useOrganization(),
    client = useQueryClient(),
    [offset, setOffset] = useState(0),
    [proposalOffset, setProposalOffset] = useState(0),
    [selected, setSelected] = useState<Article>();
  const path = `${organizationPath(organizationID)}/articles/${article.id}`;
  const revisions = useQuery({
    queryKey: ["revisions", user.data?.id, article.id, offset],
    queryFn: ({ signal }) =>
      api<Article[]>(`${path}/revisions?offset=${offset}&limit=50`, { signal }),
  });
  const proposals = useQuery({
    queryKey: ["proposals", user.data?.id, article.id, proposalOffset],
    queryFn: ({ signal }) =>
      api<Proposal[]>(`${path}/proposals?offset=${proposalOffset}&limit=50`, {
        signal,
      }),
  });
  async function review(proposal: Proposal, accept: boolean) {
    const reason = accept ? undefined : window.prompt("请输入驳回原因（必填）");
    if (!accept && !reason) return;
    await execute(async () => {
      await api(
        `${path}/proposals/${proposal.id}/${accept ? "accept" : "reject"}`,
        { method: "POST", body: accept ? undefined : { reason } },
      );
      await reload();
      await client.invalidateQueries({ queryKey: ["proposals"] });
      await client.invalidateQueries({ queryKey: ["revisions"] });
    });
  }
  return (
    <div className="space-y-5 border-t pt-5">
      <h2 className="text-lg font-semibold">版本历史</h2>
      {revisions.isPending && <p role="status">正在读取历史…</p>}
      {!revisions.isPending && !revisions.error && !revisions.data?.length && (
        <p className="text-sm text-muted-foreground">暂无可读历史。</p>
      )}
      {revisions.error && <p role="alert">{message(revisions.error)}</p>}
      <div className="flex flex-wrap gap-3">
        {revisions.data?.map((revision) => (
          <Button
            key={revision.revision}
            variant="outline"
            onClick={() => setSelected(revision)}
          >
            v{revision.revision}
          </Button>
        ))}
      </div>
      <div className="flex gap-2">
        <Button
          variant="outline"
          disabled={!offset}
          onClick={() => setOffset(offset - 50)}
        >
          更近历史
        </Button>
        <Button
          variant="outline"
          disabled={(revisions.data?.length || 0) < 50}
          onClick={() => setOffset(offset + 50)}
        >
          更早历史
        </Button>
      </div>
      {selected && (
        <div className="space-y-3 rounded border p-4">
          <h3>
            历史 v{selected.revision} · 编辑者 {selected.editor_id || "未知"}
            {selected.editor_agent_id && ` · Agent ${selected.editor_agent_id}`}
          </h3>
          <Diff before={selected.body} after={article.body} />
          <Button variant="outline" onClick={() => restore(selected)}>
            以此历史内容创建新草稿
          </Button>
        </div>
      )}
      <h2 className="border-t pt-6 text-lg font-semibold">修改提案</h2>
      {proposals.isPending && <p role="status">正在读取提案…</p>}
      {!proposals.isPending && !proposals.error && !proposals.data?.length && (
        <p className="text-sm text-muted-foreground">暂无可读提案。</p>
      )}
      {proposals.error && <p role="alert">{message(proposals.error)}</p>}
      {proposals.data?.map((proposal) => (
        <details className="rounded border p-4" key={proposal.id}>
          <summary>
            {proposal.title} ·{" "}
            {{ pending: "待审核", accepted: "已接受", rejected: "已驳回" }[
              proposal.status
            ] || proposal.status}{" "}
            · 基础 v{proposal.base_revision}
          </summary>
          <p className="my-3">
            作者 {proposal.author_id}
            {proposal.agent_id && ` · Agent ${proposal.agent_id}`} · 分类{" "}
            {proposal.category ?? "不变"} · 标签{" "}
            {proposal.tags?.join(", ") ?? "不变"}
          </p>
          <Diff before={article.body} after={proposal.body} />
          {proposal.rejection_reason && (
            <p>驳回原因：{proposal.rejection_reason}</p>
          )}
          {proposal.reviewed_by && (
            <p>
              审核人 {proposal.reviewed_by} · {proposal.reviewed_at}
            </p>
          )}
          {proposal.status === "pending" && (
            <div className="mt-3 flex gap-3">
              <Button
                disabled={busy}
                onClick={() => void review(proposal, true)}
              >
                接受提案
              </Button>
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => void review(proposal, false)}
              >
                驳回提案
              </Button>
            </div>
          )}
        </details>
      ))}
      <div className="flex gap-2">
        <Button
          variant="outline"
          disabled={!proposalOffset}
          onClick={() => setProposalOffset(proposalOffset - 50)}
        >
          上页提案
        </Button>
        <Button
          variant="outline"
          disabled={(proposals.data?.length || 0) < 50}
          onClick={() => setProposalOffset(proposalOffset + 50)}
        >
          下页提案
        </Button>
      </div>
    </div>
  );
}
