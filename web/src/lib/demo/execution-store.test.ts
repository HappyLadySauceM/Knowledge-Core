import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { FIRST_ID, OWNER_ID } from "./fixtures";
import { MEMBER_ID, WRITER_ID } from "./workspace-fixtures";
import { boardColumn, latestRun, nextOccurrence } from "./task-policy";
import type { TaskInput } from "./types";

const stores: DemoStore[] = [];
function create() {
  const store = new DemoStore();
  stores.push(store);
  return store;
}
async function commit<T>(promise: Promise<T>) {
  await vi.advanceTimersByTimeAsync(600);
  return promise;
}
const input: TaskInput = {
  title: "直接编辑文档",
  instruction: "补充一条有证据的协作经验。",
  document: FIRST_ID,
  agent: WRITER_ID,
  conversation: "",
  files: [],
};
function last(store: DemoStore, taskId: string) {
  const state = store.getSnapshot();
  return latestRun(
    state,
    state.tasks.find((t) => t.id === taskId)!,
  )!;
}

describe("versioned documents, execution attempts and explicit schedules", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-10-09T00:00:00Z"));
  });
  afterEach(() => {
    stores.splice(0).forEach((s) => s.dispose());
    vi.useRealTimers();
  });
  it("lets an authorized Agent save a draft version without changing the published snapshot", async () => {
    const store = create(),
      original = structuredClone(store.getSnapshot().published[FIRST_ID]);
    const id = store.createTask(input);
    await vi.runAllTimersAsync();
    const document = store
      .getSnapshot()
      .documents.find((d) => d.id === FIRST_ID)!;
    expect(document).toMatchObject({
      revision: 24,
      edited_by: WRITER_ID,
      edit_source: "agent",
      source_run: last(store, id).id,
    });
    expect(document.body).toContain(input.instruction);
    expect(store.getSnapshot().published[FIRST_ID]).toEqual(original);
    expect(store.getSnapshot().revisions[FIRST_ID][0]).toEqual(document);
    expect(store.getSnapshot().proposals[FIRST_ID]).toHaveLength(4);
  });
  it("retains conflicting output, converts it once to a proposal and retries under the same task identity", async () => {
    const store = create(),
      before = store.getSnapshot().documents[0];
    const id = store.createTask(input);
    await commit(
      store.save(
        FIRST_ID,
        { ...before, body: "新的用户编辑" },
        before.revision,
      ),
    );
    await vi.runAllTimersAsync();
    const first = last(store, id);
    expect(first.status).toBe("conflicted");
    expect(first.output?.body).toContain(before.body);
    expect(store.getSnapshot().documents[0].body).toBe("新的用户编辑");
    store.convertRunToProposal(first.id);
    expect(store.getSnapshot().proposals[FIRST_ID][0].base_revision).toBe(23);
    expect(() => store.convertRunToProposal(first.id)).toThrow("不能转");
    expect(store.retryTask(id)).toBe(id);
    await vi.runAllTimersAsync();
    expect(last(store, id)).toMatchObject({
      status: "succeeded",
      attempt: 2,
      base: 24,
    });
    expect(
      store.getSnapshot().runs.find((r) => r.id === first.id)?.output,
    ).toEqual(first.output);
    expect(store.getSnapshot().tasks.filter((t) => t.id === id)).toHaveLength(
      1,
    );
    expect(store.getSnapshot().documents[0].revision).toBe(25);
  });
  it("moves the task between board columns using the latest attempt", async () => {
    const store = create(),
      id = store.createTask(input),
      task = store.getSnapshot().tasks.find((t) => t.id === id)!;
    expect(boardColumn(store.getSnapshot(), task)).toBe("running");
    store.cancelTask(id);
    expect(boardColumn(store.getSnapshot(), task)).toBe("finished");
    store.retryTask(id);
    expect(boardColumn(store.getSnapshot(), task)).toBe("running");
    await vi.runAllTimersAsync();
    expect(boardColumn(store.getSnapshot(), task)).toBe("finished");
  });
  it("does not commit after scope revocation and hides private working copies from a downgraded actor", async () => {
    const store = create(),
      document = store
        .getSnapshot()
        .documents.find((d) => d.visibility === "private")!;
    const profile = store.getSnapshot().agents.find((a) => a.id === WRITER_ID)!;
    await commit(
      store.saveAgent({ ...profile, documents: [document.id] }, "写作助手"),
    );
    const id = store.createTask({ ...input, document: document.id });
    await commit(store.saveAgent({ ...profile, documents: [] }, "写作助手"));
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("blocked");
    expect(
      store.getSnapshot().documents.find((d) => d.id === document.id),
    ).toEqual(document);
    store.setActor(MEMBER_ID);
    expect(
      store.canViewRunResult(
        store.getSnapshot().tasks.find((t) => t.id === id)!,
        last(store, id),
      ),
    ).toBe(false);
  });
  it("blocks commands without a sandbox, then permits only synthetic execution and explicit attachment import", async () => {
    const store = create(),
      id = store.createTask({ ...input, requiresCommand: true });
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("blocked");
    expect(last(store, id).output).toBeUndefined();
    expect(store.getSnapshot().documents[0].revision).toBe(23);
    const profile = store.getSnapshot().agents.find((a) => a.id === WRITER_ID)!;
    await commit(
      store.saveAgent(
        { ...profile, sandbox: "demo", tools: [...profile.tools, "execute"] },
        "写作助手",
      ),
    );
    store.retryTask(id);
    await vi.runAllTimersAsync();
    const run = last(store, id);
    expect(run.output?.attachments).toHaveLength(1);
    const count = store.getSnapshot().assets.length;
    store.importRunAttachment(run.id, 0);
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().assets).toHaveLength(count + 1);
    expect(store.getSnapshot().assets[0]).toMatchObject({
      kind: "document",
      visibility: "private",
      status: "ready",
    });
    expect(() => store.importRunAttachment(run.id, 0)).toThrow("不可导入");
  });
  it("does not let a Skill grant absent tools or resources", async () => {
    const store = create(),
      profile = store.getSnapshot().agents.find((a) => a.id === WRITER_ID)!;
    await commit(
      store.saveAgent(
        { ...profile, tools: ["read", "proposal"], skills: ["writing"] },
        "写作助手",
      ),
    );
    expect(() => store.createTask({ ...input, skill: "writing" })).toThrow(
      "工具权限",
    );
    expect(() =>
      store.createTask({ ...input, mode: "proposal", skill: "proofreading" }),
    ).toThrow("Skill");
  });
  it("overwrites an attachment while public references keep the stable ID", async () => {
    const store = create(),
      original = store.getSnapshot().documents[0];
    await commit(store.updateAssets(["asset-guide"], { visibility: "public" }));
    const saved = await commit(
      store.save(
        FIRST_ID,
        { ...original, body: "[指南](asset:asset-guide)" },
        original.revision,
      ),
    );
    await commit(store.publish(FIRST_ID, saved.revision));
    const published = structuredClone(store.getSnapshot().published[FIRST_ID]);
    const replacement = store.replaceFile(
      "asset-guide",
      new File(["new content"], "新版指南.pdf", { type: "application/pdf" }),
    );
    await vi.runAllTimersAsync();
    const asset = store
      .getSnapshot()
      .assets.find((a) => a.id === "asset-guide")!;
    await replacement;
    expect(asset.name).toBe("新版指南.pdf");
    expect(store.getSnapshot().published[FIRST_ID]).toEqual(published);
    expect(published.body).toBe("[指南](asset:asset-guide)");
    const rejected = expect(store.deleteAssets([asset.id])).rejects.toThrow(
      "引用",
    );
    await vi.advanceTimersByTimeAsync(600);
    await rejected;
  });
  it("keeps the original image after a corrupt replacement fails", async () => {
    const store = create();
    const replacement = expect(
      store.replaceFile(
        "asset-cover",
        new File(["not png"], "损坏.png", { type: "image/png" }),
      ),
    ).rejects.toThrow("图片类型");
    await vi.runAllTimersAsync();
    const asset = store
      .getSnapshot()
      .assets.find((a) => a.id === "asset-cover")!;
    await replacement;
    expect(asset.status).toBe("ready");
    expect(asset.preview).toBe("/demo-cover.png");
  });
  it("records overlap skips and pauses only future triggers, preserving running executions", async () => {
    const store = create(),
      id = store.triggerSchedule("schedule-daily")!;
    expect(store.triggerSchedule("schedule-daily")).toBeUndefined();
    expect(store.getSnapshot().schedules[0].history[0].status).toBe("skipped");
    store.setScheduleEnabled("schedule-daily", false);
    expect(() => store.triggerSchedule("schedule-daily")).toThrow("暂停");
    expect(last(store, id).status).toBe("running");
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("succeeded");
    vi.setSystemTime(new Date("2026-10-20T08:00:00Z"));
    store.setScheduleEnabled("schedule-daily", true);
    expect(store.getSnapshot().schedules[0].nextAt).toBe(
      "2026-10-21T01:00:00.000Z",
    );
    expect(
      store
        .getSnapshot()
        .tasks.filter((t) => t.scheduleId === "schedule-daily"),
    ).toHaveLength(1);
    store.triggerSchedule("schedule-daily");
    expect(
      store
        .getSnapshot()
        .tasks.filter((t) => t.scheduleId === "schedule-daily"),
    ).toHaveLength(2);
  });
  it("fires one-time plans once and deletes a schedule without deleting its task history", async () => {
    const store = create();
    await commit(
      store.saveSchedule({
        id: "once",
        name: "一次性整理",
        enabled: true,
        kind: "once",
        date: "2026-10-10",
        time: "09:00",
        weekday: 1,
        input,
      }),
    );
    const id = store.triggerSchedule("once")!;
    expect(
      store.getSnapshot().schedules.find((s) => s.id === "once")?.enabled,
    ).toBe(false);
    expect(() => store.triggerSchedule("once")).toThrow("暂停");
    store.deleteSchedule("once");
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().tasks.find((t) => t.id === id)?.actor).toBe(
      OWNER_ID,
    );
    expect(last(store, id).status).toBe("succeeded");
  });
  it("computes daily and weekly times in Asia/Shanghai and rejects malformed or past one-time dates", () => {
    const after = new Date("2026-10-09T02:00:00Z");
    expect(
      nextOccurrence(
        { kind: "daily", time: "09:00", weekday: 1, date: "" },
        after,
      ),
    ).toBe("2026-10-10T01:00:00.000Z");
    expect(
      nextOccurrence(
        { kind: "weekly", time: "09:00", weekday: 1, date: "" },
        after,
      ),
    ).toBe("2026-10-12T01:00:00.000Z");
    expect(() =>
      nextOccurrence(
        { kind: "once", date: "2027-02-30", time: "09:00", weekday: 1 },
        after,
      ),
    ).toThrow("日期");
    expect(() =>
      nextOccurrence(
        { kind: "once", date: "2026-10-08", time: "09:00", weekday: 1 },
        after,
      ),
    ).toThrow("未来");
  });
  it("preserves original files when replacement is cancelled or identity changes", async () => {
    const store = create(),
      before = store.getSnapshot().assets.find((a) => a.id === "asset-guide")!;
    const cancelled = expect(
      store.replaceFile(
        before.id,
        new File(["new"], "new.pdf", { type: "application/pdf" }),
      ),
    ).rejects.toThrow("取消");
    store.cancelReplacement(before.id);
    await cancelled;
    expect(store.getSnapshot().assets.find((a) => a.id === before.id)).toBe(
      before,
    );
    const revoked = expect(
      store.replaceFile(
        before.id,
        new File(["new"], "new.pdf", { type: "application/pdf" }),
      ),
    ).rejects.toThrow("变化");
    store.setActor(MEMBER_ID);
    await vi.runAllTimersAsync();
    await revoked;
    expect(store.getSnapshot().assets.find((a) => a.id === before.id)).toBe(
      before,
    );
  });
});
