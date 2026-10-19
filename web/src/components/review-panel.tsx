"use client";
import dynamic from "next/dynamic";
import { useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Clock3,
  GitCompareArrows,
  History,
  LoaderCircle,
  MessageSquareText,
  XCircle,
} from "lucide-react";
import { useDemo } from "./prototype-context";
import { Button } from "./ui/button";
import { Badge } from "./ui/badge";
import { Textarea } from "./ui/textarea";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "./ui/dialog";
import { Markdown } from "./markdown";
import type { Document, Proposal } from "@/lib/demo/types";

const Diff = dynamic(() => import("./merge-view"), {
  ssr: false,
  loading: () => (
    <p className="p-6 text-sm text-muted-foreground">正在加载差异…</p>
  ),
});
const statusText = {
  pending: "待审核",
  accepted: "已接受",
  rejected: "已驳回",
};
export function ReviewPanel({
  document,
  pending,
  onReview,
}: {
  document: Document;
  pending: boolean;
  onReview: (
    proposal: Proposal,
    action: "accept" | "reject",
    reason?: string,
  ) => Promise<boolean>;
}) {
  const { state, store } = useDemo();
  const proposals = (state.proposals[document.id] ?? []).filter(
    (p) => !p.memorySources || store.canReadSources(p.memorySources),
  );
  const [selection, setSelected] = useState<Proposal | null>(null),
    [reason, setReason] = useState(""),
    [reasonError, setReasonError] = useState(""),
    [page, setPage] = useState(1);
  const selected = proposals.find((p) => p.id === selection?.id) ?? null;
  const base =
    selected &&
    store.canReadReference({
      kind: "document",
      id: document.id,
      version: selected.base_revision,
    }) &&
    state.revisions[document.id]?.find(
      (r) => r.revision === selected.base_revision,
    );
  async function act(action: "accept" | "reject") {
    if (!selected) return;
    if (action === "reject" && !reason.trim()) {
      setReasonError("请填写驳回理由。");
      return;
    }
    if (await onReview(selected, action, reason)) {
      setSelected(null);
      setReason("");
      setReasonError("");
    }
  }
  return (
    <>
      <div className="flex items-center justify-between">
        <h2 className="flex items-center gap-2 text-xs font-semibold">
          <MessageSquareText className="size-3.5" />
          修改提案
        </h2>
        <span className="text-[10px] text-muted-foreground">
          {proposals.filter((p) => p.status === "pending").length} 待审核
        </span>
      </div>
      <p className="mb-4 mt-2 text-[11px] leading-5 text-muted-foreground">
        通过明确的修改与审核，让讨论有据可查。
      </p>
      {!proposals.length ? (
        <p className="rounded-lg border border-dashed p-5 text-center text-xs text-muted-foreground">
          还没有修改提案
        </p>
      ) : (
        <div className="space-y-3">
          {proposals.slice((page - 1) * 4, page * 4).map((p) => {
            const Icon =
              p.status === "pending"
                ? Clock3
                : p.status === "accepted"
                  ? CheckCircle2
                  : XCircle;
            return (
              <button
                key={p.id}
                disabled={pending}
                className="w-full rounded-lg border bg-card p-3 text-left transition-colors hover:border-primary/50 disabled:opacity-50"
                onClick={() => {
                  setSelected(p);
                  setReason("");
                  setReasonError("");
                }}
              >
                <div className="mb-2 flex items-center justify-between">
                  <span className="inline-flex items-center gap-1.5 text-[10px] text-muted-foreground">
                    <Icon className="size-3" />
                    {statusText[p.status]}
                  </span>
                  <span className="text-[10px] text-muted-foreground">
                    基于 v{p.base_revision}
                  </span>
                </div>
                <p className="line-clamp-2 text-xs font-medium leading-5">
                  {p.title}
                </p>
                {p.status === "pending" &&
                p.base_revision !== document.revision ? (
                  <p className="mt-2 text-[10px] text-destructive">
                    基础版本已过期
                  </p>
                ) : null}
                <span className="mt-3 inline-flex items-center gap-1 text-[10px] text-primary">
                  <GitCompareArrows className="size-3" />
                  查看差异与审核
                </span>
              </button>
            );
          })}
        </div>
      )}
      {proposals.length > 4 && (
        <div className="mt-3 flex items-center justify-between text-[11px]">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="提案上一页"
            disabled={page === 1}
            onClick={() => setPage(page - 1)}
          >
            <ArrowLeft className="size-3" />
          </Button>
          <span>
            {page} / {Math.ceil(proposals.length / 4)}
          </span>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="提案下一页"
            disabled={page >= Math.ceil(proposals.length / 4)}
            onClick={() => setPage(page + 1)}
          >
            <ArrowRight className="size-3" />
          </Button>
        </div>
      )}
      <Dialog
        open={Boolean(selected)}
        onOpenChange={(open) => {
          if (!pending && !open) setSelected(null);
        }}
      >
        <DialogContent
          className="max-h-[85vh] overflow-y-auto sm:max-w-4xl"
          onEscapeKeyDown={(event) => {
            if (pending) event.preventDefault();
          }}
          onInteractOutside={(event) => {
            if (pending) event.preventDefault();
          }}
        >
          <DialogHeader>
            <DialogTitle>提案差异与审核</DialogTitle>
            <DialogDescription>
              基础版本 v{selected?.base_revision} → 提案内容 · 当前草稿 v
              {document.revision}
            </DialogDescription>
          </DialogHeader>
          {selected && (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="text-sm font-medium">{selected.title}</p>
                <Badge variant="secondary">{statusText[selected.status]}</Badge>
              </div>
              {selected.base_revision !== document.revision &&
                selected.status === "pending" && (
                  <p
                    role="note"
                    className="rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
                  >
                    基础版本已过期。接受会被拒绝，原提案保持待审核；你仍可明确驳回。
                  </p>
                )}
              {base ? (
                <Diff
                  before={`${base.title}\n\n${base.body}`}
                  after={`${selected.title}\n\n${selected.body}`}
                />
              ) : (
                <p className="text-sm text-muted-foreground">
                  基础版本不可用，暂时无法展示差异。
                </p>
              )}
              {selected.reviewed_at && (
                <p className="text-xs text-muted-foreground">
                  审核人：
                  {state.members.find((m) => m.id === selected.reviewed_by)
                    ?.name ?? selected.reviewed_by}{" "}
                  · {new Date(selected.reviewed_at).toLocaleString("zh-CN")}
                </p>
              )}
              {selected.rejection_reason && (
                <p className="rounded-lg bg-muted p-3 text-sm">
                  驳回理由：{selected.rejection_reason}
                </p>
              )}
              {selected.status === "pending" && (
                <>
                  <label className="space-y-2 text-sm">
                    <span>
                      驳回理由{" "}
                      <span className="text-xs text-muted-foreground">
                        驳回时必填
                      </span>
                    </span>
                    <Textarea
                      aria-label="驳回理由"
                      placeholder="说明需要修改的原因，让下一次提案更明确。"
                      value={reason}
                      maxLength={2000}
                      onChange={(event) => {
                        setReason(event.target.value);
                        setReasonError("");
                      }}
                      disabled={pending}
                    />
                  </label>
                  {reasonError && (
                    <p role="alert" className="text-sm text-destructive">
                      {reasonError}
                    </p>
                  )}
                  <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
                    <Button
                      variant="outline"
                      disabled={pending}
                      onClick={() => act("reject")}
                    >
                      <XCircle className="size-4" />
                      驳回提案
                    </Button>
                    <Button disabled={pending} onClick={() => act("accept")}>
                      {pending ? (
                        <LoaderCircle className="size-4 animate-spin" />
                      ) : (
                        <CheckCircle2 className="size-4" />
                      )}
                      接受提案
                    </Button>
                  </div>
                </>
              )}
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

export function HistoryPanel({ document }: { document: Document }) {
  const { state, store } = useDemo();
  const revisions = (state.revisions[document.id] ?? []).filter((r) =>
    store.canReadReference({
      kind: "document",
      id: document.id,
      version: r.revision,
    }),
  );
  const [page, setPage] = useState(1),
    [selection, setSelected] = useState<Document | null>(null);
  const selected =
    revisions.find((r) => r.revision === selection?.revision) ?? null;
  return (
    <>
      <h2 className="mb-4 flex items-center gap-2 text-xs font-semibold">
        <History className="size-3.5" />
        版本历史
      </h2>
      <div className="space-y-1">
        {revisions.slice((page - 1) * 5, page * 5).map((r) => (
          <button
            className="flex w-full items-center justify-between rounded-md px-2 py-2.5 text-left hover:bg-muted"
            key={r.revision}
            aria-label={`查看版本 v${r.revision}`}
            onClick={() => setSelected(r)}
          >
            <span className="text-xs font-medium">
              v{r.revision}
              <span className="ml-2 font-normal text-muted-foreground">
                {r.revision === document.revision
                  ? "当前草稿"
                  : r.revision === document.published_revision
                    ? "已发布版本"
                    : "历史版本"}
              </span>
            </span>
            <History className="size-3 text-muted-foreground" />
          </button>
        ))}
      </div>
      <div className="mt-3 flex items-center justify-between text-[11px] text-muted-foreground">
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="历史上一页"
          disabled={page <= 1}
          onClick={() => setPage(page - 1)}
        >
          <ArrowLeft className="size-3" />
        </Button>
        <span>
          {page} / {Math.max(1, Math.ceil(revisions.length / 5))}
        </span>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="历史下一页"
          disabled={page >= Math.ceil(revisions.length / 5)}
          onClick={() => setPage(page + 1)}
        >
          <ArrowRight className="size-3" />
        </Button>
      </div>
      <p className="mt-4 text-[11px] leading-5 text-muted-foreground">
        历史版本只读。查看记录不会覆盖当前编辑内容。
      </p>
      <Dialog
        open={Boolean(selected)}
        onOpenChange={(open) => {
          if (!open) setSelected(null);
        }}
      >
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>版本 v{selected?.revision} · 只读历史</DialogTitle>
            <DialogDescription>
              这是已保存的不可变记录，不会替换当前草稿。
            </DialogDescription>
          </DialogHeader>
          {selected && (
            <>
              <h2 className="text-xl font-semibold">{selected.title}</h2>
              <Markdown source={selected.body} />
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
