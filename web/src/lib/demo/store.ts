import { createFixtures, ORG_ID } from "./fixtures";
import type { Document, Draft, Proposal, Scenario } from "./types";
import { ExecutionStore } from "./execution-store";
import { assetReferences, validateAssets } from "./assets";

function wait(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException("Read aborted", "AbortError"));
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", abort);
      resolve();
    }, ms);
    function abort() {
      clearTimeout(timer);
      signal?.removeEventListener("abort", abort);
      reject(new DOMException("Read aborted", "AbortError"));
    }
    signal?.addEventListener("abort", abort, { once: true });
  });
}

// DemoStore implements only the prototype's editorial operations, with detached published snapshots.
// DemoStore 仅实现设计预览的编辑操作，并保留独立的发布快照。
// Writes are explicit and single-flight; errors leave the previous state intact. Nothing is persisted or sent over the network.
// 写入显式且串行；错误不改变原状态。数据不会持久化或通过网络发送。
export class DemoStore extends ExecutionStore {
  constructor() {
    super(createFixtures());
  }
  setScenario = (scenario: Scenario) =>
    this.update({ ...this.state, scenario });
  async loadDocument(
    id: string,
    signal?: AbortSignal,
  ): Promise<Document | undefined> {
    const actor = this.state.actorId;
    const captured = this.state.documents.find((a) => a.id === id);
    await wait(350, signal);
    if (this.state.scenario === "forbidden")
      throw new Error("当前演示身份无权访问这篇文档。");
    if (this.state.scenario === "failure")
      throw new Error("演示请求失败，请重试；编辑内容仍保留。");
    if (captured) this.requireDocument(id, actor);
    return captured ? structuredClone(captured) : undefined;
  }
  save(
    id: string | undefined,
    draft: Draft,
    expected: number,
  ): Promise<Document> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      const old = id
        ? this.state.documents.find((a) => a.id === id)
        : undefined;
      if (old) this.requireDocument(old.id, actor);
      assetReferences(draft.body).forEach((r) => this.asset(r.id, actor));
      const body = validateAssets(draft.body, this.state.assets);
      if (id && !old) throw new Error("文档不存在。");
      if (old && old.revision !== expected)
        throw new Error("草稿版本已变化，请核对最新记录。");
      if (
        this.state.documents.some((a) => a.slug === draft.slug && a.id !== id)
      )
        throw new Error("链接名称已被使用，请换一个名称。");
      const saved: Document = old
        ? {
            ...old,
            ...structuredClone(draft),
            body,
            edited_by: actor,
            edit_source: "human",
            source_run: undefined,
            revision: old.revision + 1,
            version: old.version + 1,
          }
        : {
            ...structuredClone(draft),
            body,
            edited_by: actor,
            edit_source: "human",
            id: crypto.randomUUID(),
            organization_id: ORG_ID,
            owner_id: actor,
            revision: 1,
            published_revision: 0,
            version: 1,
          };
      this.update({
        ...this.state,
        documents: old
          ? this.state.documents.map((a) => (a.id === id ? saved : a))
          : [saved, ...this.state.documents],
        revisions: {
          ...this.state.revisions,
          [saved.id]: [
            structuredClone(saved),
            ...(this.state.revisions[saved.id] ?? []),
          ],
        },
        proposals: {
          ...this.state.proposals,
          [saved.id]: this.state.proposals[saved.id] ?? [],
        },
      });
      return structuredClone(saved);
    });
  }
  publish(id: string, expected: number): Promise<Document> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.requireDocument(id, actor, true);
      const document = this.state.documents.find((a) => a.id === id);
      if (!document || document.revision !== expected)
        throw new Error("草稿版本已变化，请先重新读取。");
      this.assertPublicAssets(document.body);
      if (document.memorySources?.length)
        throw new Error("文档包含受限群来源，不能直接扩大公开范围。");
      const saved = {
        ...document,
        published_revision: document.revision,
        version: document.version + 1,
      };
      this.update({
        ...this.state,
        documents: this.state.documents.map((a) => (a.id === id ? saved : a)),
        published: { ...this.state.published, [id]: structuredClone(saved) },
      });
      return structuredClone(saved);
    });
  }
  unpublish(id: string, expected: number): Promise<Document> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.requireDocument(id, actor, true);
      const document = this.state.documents.find((a) => a.id === id);
      if (!document || document.version !== expected)
        throw new Error("文档版本已变化，请先重新读取。");
      const saved = {
        ...document,
        published_revision: 0,
        version: document.version + 1,
      };
      const published = { ...this.state.published };
      delete published[id];
      this.update({
        ...this.state,
        documents: this.state.documents.map((a) => (a.id === id ? saved : a)),
        published,
      });
      return structuredClone(saved);
    });
  }
  propose(
    id: string,
    title: string,
    body: string,
    base: number,
  ): Promise<void> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.requireDocument(id, actor);
      const document = this.state.documents.find((a) => a.id === id);
      if (!document || base < 1 || base > document.revision)
        throw new Error("提案基础版本无效。");
      const proposal: Proposal = {
        id: crypto.randomUUID(),
        document_id: id,
        author_id: actor,
        title,
        body: validateAssets(body, this.state.assets),
        base_revision: base,
        status: "pending",
      };
      this.update({
        ...this.state,
        proposals: {
          ...this.state.proposals,
          [id]: [proposal, ...(this.state.proposals[id] ?? [])],
        },
      });
    });
  }
  review(
    id: string,
    proposalID: string,
    action: "accept" | "reject",
    reason = "",
  ): Promise<Document> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.requireDocument(id, actor);
      const document = this.state.documents.find((a) => a.id === id),
        proposal = this.state.proposals[id]?.find((p) => p.id === proposalID);
      if (!document || !proposal) throw new Error("文档或提案不存在。");
      if (proposal.memorySources && !this.canReadSources(proposal.memorySources, actor)) throw new Error("提案来源不可访问。");
      if (proposal.status !== "pending")
        throw new Error("提案已完成审核，不能重复处理。");
      if (action === "accept" && proposal.base_revision !== document.revision)
        throw new Error("提案基础版本已过期，请保留提案并重新处理。");
      if (
        action === "reject" &&
        (!reason.trim() || [...reason.trim()].length > 2000)
      )
        throw new Error("请填写不超过 2000 字符的驳回理由。");
      const reviewed: Proposal = {
        ...proposal,
        status: action === "accept" ? "accepted" : "rejected",
        reviewed_by: actor,
        reviewed_at: new Date().toISOString(),
        ...(action === "reject" ? { rejection_reason: reason.trim() } : {}),
      };
      const saved =
        action === "accept"
          ? {
              ...document,
              title: proposal.title,
              body: proposal.body,
              category: proposal.category ?? document.category,
              tags: proposal.tags ?? document.tags,
              memorySources: structuredClone([...(document.memorySources ?? []), ...(proposal.memorySources ?? [])]),
              edited_by: actor,
              edit_source: "proposal" as const,
              source_run: undefined,
              revision: document.revision + 1,
              version: document.version + 1,
            }
          : document;
      this.update({
        ...this.state,
        documents: this.state.documents.map((a) => (a.id === id ? saved : a)),
        proposals: {
          ...this.state.proposals,
          [id]: this.state.proposals[id].map((p) =>
            p.id === proposalID ? reviewed : p,
          ),
        },
        revisions:
          action === "accept"
            ? {
                ...this.state.revisions,
                [id]: [structuredClone(saved), ...this.state.revisions[id]],
              }
            : this.state.revisions,
      });
      return structuredClone(saved);
    });
  }
}
