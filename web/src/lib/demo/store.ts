import { createFixtures, ORG_ID, OWNER_ID } from "./fixtures";
import type { Article, DemoState, Draft, Proposal, Scenario } from "./types";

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
export class DemoStore {
  private state: DemoState = createFixtures();
  private listeners = new Set<() => void>();
  private writing = false;
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };
  private update(state: DemoState) {
    this.state = state;
    this.listeners.forEach((fn) => fn());
  }
  setScenario = (scenario: Scenario) =>
    this.update({ ...this.state, scenario });
  async loadArticle(
    id: string,
    signal?: AbortSignal,
  ): Promise<Article | undefined> {
    const captured = this.state.articles.find((a) => a.id === id);
    await wait(350, signal);
    if (this.state.scenario === "forbidden")
      throw new Error("当前演示身份无权访问这篇文章。");
    if (this.state.scenario === "failure")
      throw new Error("演示请求失败，请重试；编辑内容仍保留。");
    return captured ? structuredClone(captured) : undefined;
  }
  private async write<T>(operation: () => T): Promise<T> {
    if (this.writing) throw new Error("已有操作正在执行，请稍后重试。");
    this.writing = true;
    const scenario = this.state.scenario;
    try {
      await wait(900);
      if (scenario === "forbidden")
        throw new Error("当前演示身份无权执行此操作。");
      if (scenario === "failure")
        throw new Error("演示请求失败，请重试；编辑内容仍保留。");
      if (scenario === "conflict")
        throw new Error(
          "版本或审核状态已变化；编辑内容仍保留，请核对最新记录。",
        );
      return operation();
    } finally {
      this.writing = false;
    }
  }
  save(
    id: string | undefined,
    draft: Draft,
    expected: number,
  ): Promise<Article> {
    return this.write(() => {
      const old = id ? this.state.articles.find((a) => a.id === id) : undefined;
      if (id && !old) throw new Error("文章不存在。");
      if (old && old.revision !== expected)
        throw new Error("草稿版本已变化，请核对最新记录。");
      if (this.state.articles.some((a) => a.slug === draft.slug && a.id !== id))
        throw new Error("链接名称已被使用，请换一个名称。");
      const saved: Article = old
        ? {
            ...old,
            ...structuredClone(draft),
            revision: old.revision + 1,
            version: old.version + 1,
          }
        : {
            ...structuredClone(draft),
            id: crypto.randomUUID(),
            organization_id: ORG_ID,
            owner_id: OWNER_ID,
            revision: 1,
            published_revision: 0,
            version: 1,
          };
      this.update({
        ...this.state,
        articles: old
          ? this.state.articles.map((a) => (a.id === id ? saved : a))
          : [saved, ...this.state.articles],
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
  publish(id: string, expected: number): Promise<Article> {
    return this.write(() => {
      const article = this.state.articles.find((a) => a.id === id);
      if (!article || article.revision !== expected)
        throw new Error("草稿版本已变化，请先重新读取。");
      const saved = {
        ...article,
        published_revision: article.revision,
        version: article.version + 1,
      };
      this.update({
        ...this.state,
        articles: this.state.articles.map((a) => (a.id === id ? saved : a)),
        published: { ...this.state.published, [id]: structuredClone(saved) },
      });
      return structuredClone(saved);
    });
  }
  unpublish(id: string, expected: number): Promise<Article> {
    return this.write(() => {
      const article = this.state.articles.find((a) => a.id === id);
      if (!article || article.version !== expected)
        throw new Error("文章版本已变化，请先重新读取。");
      const saved = {
        ...article,
        published_revision: 0,
        version: article.version + 1,
      };
      const published = { ...this.state.published };
      delete published[id];
      this.update({
        ...this.state,
        articles: this.state.articles.map((a) => (a.id === id ? saved : a)),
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
    return this.write(() => {
      const article = this.state.articles.find((a) => a.id === id);
      if (!article || base < 1 || base > article.revision)
        throw new Error("提案基础版本无效。");
      const proposal: Proposal = {
        id: crypto.randomUUID(),
        article_id: id,
        author_id: OWNER_ID,
        title,
        body,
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
  ): Promise<Article> {
    return this.write(() => {
      const article = this.state.articles.find((a) => a.id === id),
        proposal = this.state.proposals[id]?.find((p) => p.id === proposalID);
      if (!article || !proposal) throw new Error("文章或提案不存在。");
      if (proposal.status !== "pending")
        throw new Error("提案已完成审核，不能重复处理。");
      if (action === "accept" && proposal.base_revision !== article.revision)
        throw new Error("提案基础版本已过期，请保留提案并重新处理。");
      if (
        action === "reject" &&
        (!reason.trim() || [...reason.trim()].length > 2000)
      )
        throw new Error("请填写不超过 2000 字符的驳回理由。");
      const reviewed: Proposal = {
        ...proposal,
        status: action === "accept" ? "accepted" : "rejected",
        reviewed_by: OWNER_ID,
        reviewed_at: new Date().toISOString(),
        ...(action === "reject" ? { rejection_reason: reason.trim() } : {}),
      };
      const saved =
        action === "accept"
          ? {
              ...article,
              title: proposal.title,
              body: proposal.body,
              revision: article.revision + 1,
              version: article.version + 1,
            }
          : article;
      this.update({
        ...this.state,
        articles: this.state.articles.map((a) => (a.id === id ? saved : a)),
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
