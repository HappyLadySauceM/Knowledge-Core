import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { MEMBER_ID } from "./workspace-fixtures";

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
describe("flat attachments and text generations", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    stores.splice(0).forEach((s) => s.dispose());
    vi.useRealTimers();
  });
  it("overwrites text content and keeps conflicting or failed buffers outside store state", async () => {
    const store = create(),
      id = await commit(store.createTextFile("notes.md", "# first"));
    await commit(store.saveTextFile(id, "# second", 0));
    expect(await store.readTextFile(id)).toBe("# second");
    const before = store.getSnapshot();
    await refuses(store.saveTextFile(id, "# stale", 0), "变化");
    expect(store.getSnapshot()).toBe(before);
    store.setScenario("failure");
    await refuses(store.saveTextFile(id, "# failed", 1), "失败");
    expect(store.editToken(id)).toBe(1);
    store.setScenario("normal");
    await refuses(store.saveTextFile(id, "a".repeat(1048577), 1), "1 MiB");
    store.setActor(MEMBER_ID);
    await refuses(store.saveTextFile(id, "# denied", 1), "无权");
  });
  it("keeps group access after renaming and never publishes a restricted group source", async () => {
    const store = create(),
      group = "conversation-editorial";
    store.addGroupFiles(group, [
      new File(["notes"], "discussion.txt", { type: "text/plain" }),
    ]);
    await vi.runAllTimersAsync();
    const asset = store.getSnapshot().assets[0];
    await commit(store.updateAssets([asset.id], { name: "renamed.txt" }));
    expect(store.getSnapshot().assets[0].sourceConversation).toBe(group);
    await refuses(
      store.updateAssets([asset.id], { visibility: "public" }),
      "群来源",
    );
    store.getSnapshot().conversations[0].members = store
      .getSnapshot()
      .conversations[0].members.filter((id) => id !== MEMBER_ID);
    store.setActor(MEMBER_ID);
    expect(store.canReadAsset(store.getSnapshot().assets[0])).toBe(false);
  });
  it("keeps historical group restrictions when a document cites an older version of itself", async () => {
    const store = create(),
      state = store.getSnapshot(),
      owner = state.actorId,
      agent = state.agents[0].id,
      admin = state.members.find((m) => m.role === "admin")!;
    await commit(
      store.saveConversation({
        id: "restricted",
        name: "受限群",
        members: [owner, agent],
        document: "",
        files: [],
        owner,
      }),
    );
    const current = store.getSnapshot().documents[0],
      previous = store
        .getSnapshot()
        .revisions[current.id].find((d) => d.revision < current.revision)!;
    previous.memorySources = [
      { groupId: "restricted", messageIds: [], references: [] },
    ];
    current.memorySources = [
      {
        groupId: "conversation-editorial",
        messageIds: [],
        references: [
          { kind: "document", id: current.id, version: previous.revision },
        ],
      },
    ];
    expect(store.canReadDocument(current, owner)).toBe(true);
    expect(store.canReadDocument(current, admin.id)).toBe(false);
  });
});
