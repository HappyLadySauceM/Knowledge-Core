import { beforeEach, afterEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { FIRST_ID } from "./fixtures";

describe("in-memory editorial decisions", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  it("keeps the published snapshot detached from later drafts", async () => {
    const store = new DemoStore();
    const original = store.getSnapshot().published[FIRST_ID].body;
    const a = store.getSnapshot().documents[0];
    const result = store.save(a.id, { ...a, body: "new draft" }, a.revision);
    await vi.runAllTimersAsync();
    await result;
    expect(store.getSnapshot().published[FIRST_ID].body).toBe(original);
    expect(store.getSnapshot().documents[0].revision).toBe(24);
  });
  it("does not partially commit failed or stale writes", async () => {
    const store = new DemoStore();
    const before = store.getSnapshot();
    const a = before.documents[0];
    const write = store.save(a.id, a, 1);
    const rejected = expect(write).rejects.toThrow("版本");
    await vi.runAllTimersAsync();
    await rejected;
    expect(store.getSnapshot()).toBe(before);
    store.setScenario("failure");
    const failed = store.save(a.id, a, a.revision);
    const failure = expect(failed).rejects.toThrow("失败");
    await vi.runAllTimersAsync();
    await failure;
    expect(store.getSnapshot().documents[0]).toEqual(a);
  });
  it("rejects a proposal once without changing any document", async () => {
    const store = new DemoStore();
    const before = store.getSnapshot().documents[0];
    const review = store.review(
      FIRST_ID,
      store.getSnapshot().proposals[FIRST_ID][0].id,
      "reject",
      "缺少证据",
    );
    await vi.runAllTimersAsync();
    await review;
    expect(store.getSnapshot().documents[0]).toEqual(before);
    expect(store.getSnapshot().proposals[FIRST_ID][0].rejection_reason).toBe(
      "缺少证据",
    );
    const again = store.review(
      FIRST_ID,
      store.getSnapshot().proposals[FIRST_ID][0].id,
      "accept",
    );
    const conflict = expect(again).rejects.toThrow("审核");
    await vi.runAllTimersAsync();
    await conflict;
  });
  it("rejects stale acceptance and allows explicit rejection", async () => {
    const store = new DemoStore();
    const p = store.getSnapshot().proposals[FIRST_ID][1];
    const action = store.review(FIRST_ID, p.id, "accept");
    const failed = expect(action).rejects.toThrow("版本");
    await vi.runAllTimersAsync();
    await failed;
    expect(store.getSnapshot().proposals[FIRST_ID][1].status).toBe("pending");
    const reject = store.review(FIRST_ID, p.id, "reject", "重新整理");
    await vi.runAllTimersAsync();
    await reject;
    expect(store.getSnapshot().proposals[FIRST_ID][1].status).toBe("rejected");
  });
  it("can cancel reads and gives every store independent data", async () => {
    const store = new DemoStore(),
      controller = new AbortController();
    const read = store.loadDocument(FIRST_ID, controller.signal);
    const cancelled = expect(read).rejects.toThrow();
    controller.abort();
    await cancelled;
    store.setScenario("empty");
    expect(new DemoStore().getSnapshot().scenario).toBe("normal");
  });
});
