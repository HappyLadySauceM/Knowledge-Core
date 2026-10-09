import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { FIRST_ID } from "./fixtures";
import { WRITER_ID, MEMBER_ID } from "./workspace-fixtures";
import { latestRun } from "./task-policy";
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
async function refuses(promise: Promise<unknown>, message: string) {
  const result = expect(promise).rejects.toThrow(message);
  await Promise.all([result, vi.advanceTimersByTimeAsync(600)]);
}
const input: TaskInput = {
  title: "工作目录验证",
  instruction: "补充工作副本的来源说明。",
  agent: WRITER_ID,
  document: FIRST_ID,
  conversation: "",
  files: [],
};
function run(store: DemoStore, id: string) {
  return latestRun(
    store.getSnapshot(),
    store.getSnapshot().tasks.find((t) => t.id === id)!,
  )!;
}

describe("directory commands and run workspace lifecycle", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    stores.splice(0).forEach((s) => s.dispose());
    vi.useRealTimers();
  });
  it("keeps Agent directory numbers stable and never reuses a removed Agent's number", async () => {
    const store = create(),
      profile = store.getSnapshot().agents[0];
    await commit(
      store.saveAgent({ ...profile, id: "created-agent" }, "新 Agent"),
    );
    expect(
      store.getSnapshot().agents.find((a) => a.id === "created-agent")
        ?.workspaceNumber,
    ).toBe(2);
    const member = store
      .getSnapshot()
      .members.find((m) => m.id === "created-agent")!;
    await commit(store.updateMember({ ...member, status: "removed" }));
    await commit(
      store.saveAgent({ ...profile, id: "next-agent" }, "下一个 Agent"),
    );
    expect(
      store.getSnapshot().agents.find((a) => a.id === "next-agent")
        ?.workspaceNumber,
    ).toBe(3);
    await commit(store.saveAgent({ ...profile }, "改名 Agent"));
    expect(
      store.getSnapshot().agents.find((a) => a.id === profile.id)
        ?.workspaceNumber,
    ).toBe(0);
  });
  it("routes root uploads by type and honors explicitly chosen directories", () => {
    const store = create();
    store.addFiles(
      [
        new File(["a"], "a.png"),
        new File(["b"], "b.pdf"),
        new File(["c"], "c.zip"),
      ],
      "",
    );
    expect(
      store
        .getSnapshot()
        .assets.slice(0, 3)
        .map((a) => a.folder),
    ).toEqual(["images", "documents", "attachment"]);
    store.addFiles([new File(["d"], "d.md")], "brand");
    expect(store.getSnapshot().assets[0].folder).toBe("brand");
    expect(() =>
      store.addFiles([new File(["x"], "bad.txt")], "sandbox"),
    ).toThrow("不可写");
  });
  it("rejects mixed namespace collisions, invalid names, protected roots and subtree moves", async () => {
    const store = create();
    await commit(
      store.saveFolder({ id: "parent", name: "parent", parent: "" }),
    );
    await commit(
      store.saveFolder({ id: "child", name: "child", parent: "parent" }),
    );
    const before = store.getSnapshot();
    await refuses(store.moveEntries([], ["parent"], "child"), "子文件夹");
    await refuses(
      store.saveFolder({ id: "bad", name: "../bad", parent: "" }),
      "名称",
    );
    await refuses(
      store.saveFolder({ id: "images", name: "renamed", parent: "" }),
      "系统",
    );
    await refuses(store.createTextFile("child", "parent", ""), "支持");
    await commit(store.createTextFile("same.md", "parent", "first"));
    await refuses(
      store.saveFolder({ id: "collision", name: "same.md", parent: "parent" }),
      "同名",
    );
    expect(store.directoryPath("child")).toBe("/parent/child/");
    expect(before.folders.find((f) => f.id === "images")?.name).toBe("images");
  });
  it("preflights recursive deletion and batch moves before any partial mutation", async () => {
    const store = create();
    await commit(
      store.saveFolder({ id: "parent", name: "parent", parent: "" }),
    );
    await commit(
      store.saveFolder({ id: "child", name: "child", parent: "parent" }),
    );
    const file = await commit(
      store.createTextFile("free.md", "child", "# free"),
    );
    await commit(store.updateAssets(["asset-cover"], { folder: "child" }));
    const before = store.getSnapshot();
    await refuses(store.deleteFolder("parent"), "引用");
    expect(store.getSnapshot()).toBe(before);
    await commit(store.updateAssets(["asset-cover"], { folder: "brand" }));
    await commit(store.deleteFolder("parent"));
    expect(store.getSnapshot().assets.some((a) => a.id === file)).toBe(false);
    expect(store.getSnapshot().folders.some((f) => f.id === "child")).toBe(
      false,
    );
    await commit(store.createTextFile("same.md", "documents", ""));
    await commit(store.createTextFile("same.md", "attachment", ""));
    const ids = store
        .getSnapshot()
        .assets.filter((a) => a.name === "same.md")
        .map((a) => a.id),
      snapshot = store.getSnapshot();
    await refuses(store.moveEntries(ids, [], "images"), "同名");
    expect(store.getSnapshot()).toBe(snapshot);
  });
  it("saves immutable text versions and keeps conflicting or failed buffers outside store state", async () => {
    const store = create(),
      id = await commit(store.createTextFile("notes.md", "", "# first"));
    expect(store.getSnapshot().assets[0].folder).toBe("documents");
    await commit(store.saveTextFile(id, "# second", 1));
    expect(await store.readTextFile(id, 1)).toBe("# first");
    expect(await store.readTextFile(id)).toBe("# second");
    const before = store.getSnapshot();
    await refuses(store.saveTextFile(id, "# stale", 1), "版本");
    expect(store.getSnapshot()).toBe(before);
    store.setScenario("failure");
    await refuses(store.saveTextFile(id, "# failed", 2), "失败");
    expect(store.getSnapshot().assets.find((a) => a.id === id)?.revision).toBe(
      2,
    );
    store.setScenario("normal");
    await refuses(store.saveTextFile(id, "a".repeat(1048577), 2), "1 MiB");
    store.setActor(MEMBER_ID);
    await refuses(store.saveTextFile(id, "# denied", 2), "无权");
  });
  it("isolates concurrent runs and clears successful disposable directories while keeping results", async () => {
    const store = create(),
      first = store.createTask({ ...input, document: "" }),
      second = store.createTask({ ...input, document: "" });
    expect(run(store, first).directory?.id).not.toBe(
      run(store, second).directory?.id,
    );
    expect(() => store.cleanRunDirectory(run(store, first).id)).toThrow(
      "运行中",
    );
    await vi.runAllTimersAsync();
    for (const id of [first, second]) {
      const r = run(store, id);
      expect(r.directory?.status).toBe("cleaned");
      expect(r.output?.body).toBeTruthy();
      expect(
        store.getSnapshot().folders.some((f) => f.id === r.directory?.id),
      ).toBe(false);
    }
  });
  it("freezes retention at run creation and lets tasks override Agent defaults", async () => {
    const store = create(),
      profile = store.getSnapshot().agents.find((a) => a.id === WRITER_ID)!;
    await commit(
      store.saveAgent({ ...profile, retainWorkspace: true }, "写作助手"),
    );
    const retained = store.createTask({ ...input, document: "" }),
      temporary = store.createTask({
        ...input,
        document: "",
        retention: "cleanup",
      });
    await commit(
      store.saveAgent(
        {
          ...store.getSnapshot().agents.find((a) => a.id === WRITER_ID)!,
          retainWorkspace: false,
        },
        "改名助手",
      ),
    );
    await vi.runAllTimersAsync();
    expect(run(store, retained).directory?.status).toBe("retained");
    expect(run(store, temporary).directory?.status).toBe("cleaned");
    expect(
      store.getSnapshot().agents.find((a) => a.id === WRITER_ID)
        ?.workspaceNumber,
    ).toBe(0);
    store.cleanRunDirectory(run(store, retained).id);
    expect(run(store, retained).output).toBeTruthy();
  });
  it("cleans cancellation and prevents late writes but retains failure directories for inspection", async () => {
    const store = create(),
      id = store.createTask(input);
    store.cancelTask(id);
    await vi.runAllTimersAsync();
    expect(run(store, id).directory?.status).toBe("cleaned");
    expect(store.getSnapshot().documents[0].revision).toBe(23);
    const blocked = store.createTask({ ...input, requiresCommand: true });
    await vi.runAllTimersAsync();
    expect(run(store, blocked).directory?.status).toBe("exception");
    const previous = run(store, blocked);
    store.retryTask(blocked);
    expect(run(store, blocked).directory?.id).not.toBe(previous.directory?.id);
    store.cancelTask(blocked);
    store.cleanRunDirectory(previous.id);
    expect(
      store.getSnapshot().runs.find((r) => r.id === previous.id)?.directory
        ?.status,
    ).toBe("cleaned");
  });
  it("retains conflict differences after manual cleanup and rechecks revoked access", async () => {
    const store = create(),
      id = store.createTask(input),
      document = store.getSnapshot().documents[0];
    await commit(
      store.save(
        document.id,
        { ...document, title: "先提交" },
        document.revision,
      ),
    );
    await vi.runAllTimersAsync();
    const r = run(store, id);
    expect(r.status).toBe("conflicted");
    expect(r.directory?.status).toBe("exception");
    store.cleanRunDirectory(r.id);
    store.convertRunToProposal(r.id);
    expect(run(store, id).proposal).toBeTruthy();
    const privateRun = store.createTask({ ...input, retention: "retain" });
    await vi.runAllTimersAsync();
    const privateDirectory = run(store, privateRun).directory!.id;
    store.setActor(MEMBER_ID);
    expect(store.canViewFolder(privateDirectory)).toBe(false);
    expect(() => store.cleanRunDirectory(run(store, privateRun).id)).toThrow(
      "无权",
    );
  });
});
