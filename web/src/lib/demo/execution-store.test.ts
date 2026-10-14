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
  it("does not commit after the Agent is disabled and hides results from another member", async () => {
    const store = create(),
      document = store
        .getSnapshot()
        .documents.find((d) => d.visibility === "private")!;
    const id = store.createTask({ ...input, document: document.id });
    const member = store.getSnapshot().members.find((m) => m.id === WRITER_ID)!;
    await commit(store.updateMember({ ...member, status: "suspended" }));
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

  it("generates an attachment result and imports it only once after an explicit action", async () => {
    const store = create(),
      count = store.getSnapshot().assets.length;
    const id = store.createTask({
      ...input,
      kind: "attachment",
      document: "",
      assetAction: "generate",
      newName: "结果.md",
    });
    await vi.runAllTimersAsync();
    const run = last(store, id);
    expect(run.status).toBe("succeeded");
    expect(run.output?.attachments).toHaveLength(1);
    expect(store.getSnapshot().assets).toHaveLength(count);
    store.importRunAttachment(run.id, 0);
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().assets).toHaveLength(count + 1);
    expect(store.getSnapshot().assets[0]).toMatchObject({
      name: "结果.md",
      kind: "document",
      visibility: "private",
      status: "ready",
    });
    expect(() => store.importRunAttachment(run.id, 0)).toThrow("不可导入");
  });

  it("does not let enabled Skills expand the initiator's publication rights", async () => {
    const store = create();
    store.setActor(MEMBER_ID);
    expect(() =>
      store.createTask({ ...input, mode: "publish", skill: "writing" }),
    ).toThrow("无权");
    store.setActor(OWNER_ID);
    expect(() => store.createTask({ ...input, skill: "proofreading" })).toThrow(
      "Skill",
    );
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
  it("publishes only an explicitly requested version and applies metadata without changing the body", async () => {
    const store = create(),
      before = structuredClone(store.getSnapshot().documents[0]);
    const id = store.createTask({
      ...input,
      mode: "publish",
      documentAction: "metadata",
      category: "方法",
      tags: ["协作", "检索"],
    });
    await vi.runAllTimersAsync();
    expect(last(store, id)).toMatchObject({
      status: "succeeded",
      publication: { status: "published", revision: 24 },
    });
    expect(store.getSnapshot().published[FIRST_ID]).toMatchObject({
      body: before.body,
      revision: 24,
      category: "方法",
      tags: ["协作", "检索"],
    });
  });
  it("blocks private references and group sources without losing generated output or changing public data", async () => {
    const store = create(),
      before = structuredClone(store.getSnapshot().published[FIRST_ID]);
    const id = store.createTask({
      ...input,
      mode: "publish",
      instruction: "参考 [私有附件](asset:asset-guide)",
    });
    await vi.runAllTimersAsync();
    expect(last(store, id)).toMatchObject({
      status: "blocked",
      publication: { status: "blocked" },
    });
    expect(last(store, id).output?.body).toContain("asset-guide");
    expect(store.getSnapshot().published[FIRST_ID]).toEqual(before);
    expect(store.getSnapshot().documents[0].revision).toBe(23);
    const grouped = store.createTask({
      ...input,
      mode: "publish",
      conversation: "conversation-editorial",
    });
    await vi.runAllTimersAsync();
    expect(last(store, grouped).status).toBe("blocked");
  });
  it("retrieves readable matching documents without modifying them", async () => {
    const store = create(),
      reference = structuredClone(store.getSnapshot().documents[1]);
    const id = store.createTask({ ...input, instruction: reference.title });
    await vi.runAllTimersAsync();
    expect(last(store, id).workspace.documents?.map((d) => d.id)).toContain(
      reference.id,
    );
    expect(
      store.getSnapshot().documents.find((d) => d.id === reference.id),
    ).toEqual(reference);
    const task = store.getSnapshot().tasks.find((t) => t.id === id)!;
    reference.visibility = "private";
    store.setActor(MEMBER_ID);
    expect(store.canViewRunResult(task, last(store, id))).toBe(false);
  });
  it("cancels late writes and leaves a cancelled attempt immutable after retry", async () => {
    const store = create(),
      id = store.createTask(input);
    store.cancelTask(id);
    const before = structuredClone(last(store, id));
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().documents[0].revision).toBe(23);
    store.retryTask(id);
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().runs.find((r) => r.id === before.id)).toEqual(
      before,
    );
    expect(last(store, id).attempt).toBe(2);
  });
  it("edits only the selected attachment and refuses deletion while referenced", async () => {
    const store = create(),
      reference = structuredClone(
        store.getSnapshot().assets.find((a) => a.id === "asset-notes"),
      );
    const id = store.createTask({
      ...input,
      kind: "attachment",
      document: "",
      asset: "asset-other",
      assetAction: "rename",
      newName: "改名.fig",
      files: ["asset-notes"],
    });
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("succeeded");
    expect(
      store.getSnapshot().assets.find((a) => a.id === "asset-other")?.name,
    ).toBe("改名.fig");
    expect(
      store.getSnapshot().assets.find((a) => a.id === "asset-notes"),
    ).toEqual(reference);
    const deletion = store.createTask({
      ...input,
      kind: "attachment",
      document: "",
      asset: "asset-cover",
      assetAction: "delete",
    });
    await vi.runAllTimersAsync();
    expect(last(store, deletion).status).toBe("blocked");
    expect(store.getSnapshot().assets.some((a) => a.id === "asset-cover")).toBe(
      true,
    );
  });
  it("requires explicit permission to replace public assets and detects stale input generations", async () => {
    const store = create();
    await commit(store.updateAssets(["asset-notes"], { visibility: "public" }));
    const replacement = await commit(
      store.createTextFile("新正文.md", "new body"),
    );
    const request = {
      ...input,
      kind: "attachment" as const,
      document: "",
      asset: "asset-notes",
      assetAction: "replace" as const,
      replacement,
    };
    expect(() => store.createTask(request)).toThrow("明确允许");
    const id = store.createTask({ ...request, allowPublicReplacement: true });
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("succeeded");
    expect(await store.readTextFile("asset-notes")).toBe("new body");
    const stale = store.createTask({
      ...request,
      allowPublicReplacement: true,
    });
    await commit(store.saveTextFile(replacement, "changed", 0));
    await vi.runAllTimersAsync();
    expect(last(store, stale).status).toBe("conflicted");
    expect(await store.readTextFile("asset-notes")).toBe("new body");
  });
  it("does not promote a schedule owner's rights when an administrator triggers it", async () => {
    const store = create();
    store.setActor(MEMBER_ID);
    await commit(
      store.saveSchedule({
        id: "member-plan",
        name: "成员任务",
        enabled: true,
        kind: "daily",
        date: "",
        time: "09:00",
        weekday: 1,
        input: { ...input, document: "", mode: "publish" },
      }),
    );
    const schedule = store
      .getSnapshot()
      .schedules.find((s) => s.id === "member-plan")!;
    schedule.input.document = FIRST_ID;
    store.setActor(OWNER_ID);
    expect(() => store.triggerSchedule(schedule.id)).toThrow("无权");
    expect(
      store.getSnapshot().tasks.some((t) => t.scheduleId === schedule.id),
    ).toBe(false);
  });
  it.each(["cancel", "dispose"] as const)(
    "does not commit a prepared replacement after %s during asynchronous processing",
    async (stop) => {
      const store = create(),
        source = await commit(
          store.createTextFile("replacement.md", "new body"),
        );
      const before = structuredClone(
        store.getSnapshot().assets.find((a) => a.id === "asset-notes"),
      );
      let ready!: () => void;
      const raster = vi
        .spyOn(
          store as unknown as { rasterPreview: () => Promise<undefined> },
          "rasterPreview",
        )
        .mockImplementation(
          () =>
            new Promise((resolve) => {
              ready = () => resolve(undefined);
            }),
        );
      const id = store.createTask({
        ...input,
        kind: "attachment",
        document: "",
        asset: "asset-notes",
        assetAction: "replace",
        replacement: source,
      });
      await vi.advanceTimersByTimeAsync(1800);
      expect(last(store, id).status).toBe("running");
      if (stop === "cancel") store.cancelTask(id);
      else store.dispose();
      const stopped = store.getSnapshot();
      ready();
      await vi.runAllTimersAsync();
      if (stop === "cancel") expect(last(store, id).status).toBe("cancelled");
      else expect(store.getSnapshot()).toBe(stopped);
      expect(
        store.getSnapshot().assets.find((a) => a.id === "asset-notes"),
      ).toEqual(before);
      expect(await store.readTextFile("asset-notes")).toContain("研究笔记");
      raster.mockRestore();
    },
  );
  it("protects reference attachments even when a delete task targets its own input", async () => {
    const store = create(),
      id = store.createTask({
        ...input,
        kind: "attachment",
        document: "",
        asset: "asset-other",
        assetAction: "delete",
        files: ["asset-other"],
      });
    await vi.runAllTimersAsync();
    expect(last(store, id).status).toBe("blocked");
    expect(store.getSnapshot().assets.some((a) => a.id === "asset-other")).toBe(
      true,
    );
  });
  it("keeps group provenance after accepting an Agent proposal and blocks later public promotion", async () => {
    const store = create(),
      published = structuredClone(store.getSnapshot().published[FIRST_ID]),
      task = store.createTask({
        ...input,
        conversation: "conversation-editorial",
        mode: "proposal",
      });
    await vi.runAllTimersAsync();
    const proposal = last(store, task).proposal!;
    const saved = await commit(store.review(FIRST_ID, proposal, "accept"));
    expect(saved.memorySources?.[0].groupId).toBe("conversation-editorial");
    const blocked = expect(
      store.publish(FIRST_ID, saved.revision),
    ).rejects.toThrow("群来源");
    await vi.advanceTimersByTimeAsync(600);
    await blocked;
    expect(store.getSnapshot().published[FIRST_ID]).toEqual(published);
    const admin = store.getSnapshot().members.find((m) => m.role === "admin")!;
    store.getSnapshot().conversations[0].members = store
      .getSnapshot()
      .conversations[0].members.filter((id) => id !== admin.id);
    store.setActor(admin.id);
    expect(
      store.canReadReference({
        kind: "document",
        id: FIRST_ID,
        version: saved.revision,
      }),
    ).toBe(false);
  });
  it("records an execution failure separately from authorization blocking", async () => {
    const store = create(),
      task = store.createTask(input);
    store.setScenario("failure");
    await vi.runAllTimersAsync();
    expect(last(store, task).status).toBe("failed");
    expect(store.getSnapshot().documents[0].revision).toBe(23);
  });
});
