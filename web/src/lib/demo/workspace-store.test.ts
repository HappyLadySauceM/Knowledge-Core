import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { FIRST_ID, OWNER_ID } from "./fixtures";
import {
  ADMIN_ID,
  MEMBER_ID,
  REVIEWER_ID,
  WRITER_ID,
} from "./workspace-fixtures";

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
  const assertion = expect(promise).rejects.toThrow(message);
  await vi.advanceTimersByTimeAsync(600);
  await assertion;
}
const taskInput = {
  title: "补充案例",
  instruction: "把协作过程写清楚。",
  agent: WRITER_ID,
  conversation: "conversation-editorial",
  document: FIRST_ID,
  files: [],
  mode: "proposal" as const,
};

describe("shared organization, assets and collaboration decisions", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    stores.splice(0).forEach((store) => store.dispose());
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });
  it("configures a custom API connection without retaining its demo key and binds an Agent", async () => {
    const store = create();
    const connection = {
      id: "custom-ai",
      name: "本地连接",
      provider: "自定义",
      protocol: "openai" as const,
      baseUrl: "http://localhost:8000/v1",
      models: ["local-model"],
      keyConfigured: false,
    };
    await commit(store.saveAIConnection(connection, "demo-secret"));
    expect(JSON.stringify(store.getSnapshot())).not.toContain("demo-secret");
    const agent = store.getSnapshot().agents[0];
    await commit(
      store.saveAgent(
        { ...agent, connection: connection.id, model: "local-model" },
        "写作助手",
      ),
    );
    await refuses(store.deleteAIConnection(connection.id), "Agent 使用");
    await refuses(
      store.saveAIConnection({ ...connection, models: ["other-model"] }),
      "正在使用的模型",
    );
    expect(
      store.getSnapshot().aiConnections.find((c) => c.id === connection.id)
        ?.models,
    ).toEqual(["local-model"]);
    await commit(store.saveAgent(agent, "写作助手"));
    await commit(store.deleteAIConnection(connection.id));
    expect(
      store.getSnapshot().aiConnections.some((c) => c.id === connection.id),
    ).toBe(false);
  });
  it("rejects non-demo credentials, invalid endpoints and unauthorized API management", async () => {
    const store = create();
    const connection = {
      ...store.getSnapshot().aiConnections[0],
      id: "invalid-ai",
    };
    await refuses(
      store.saveAIConnection(connection, "sk-real-key"),
      "占位密钥",
    );
    await refuses(
      store.saveAIConnection(
        { ...connection, baseUrl: "https://user:secret@example.invalid" },
        "demo-key",
      ),
      "API 地址",
    );
    await refuses(store.saveAIConnection(connection), "演示 API Key");
    store.setActor(MEMBER_ID);
    await refuses(store.saveAIConnection(connection, "demo-key"), "当前角色");
    await refuses(store.deleteAIConnection("connection-a"), "当前角色");
    expect(store.getSnapshot().aiConnections).toHaveLength(2);
  });
  it("protects ownership and prevents an administrator from granting admin", async () => {
    const store = create(),
      before = store.getSnapshot();
    await refuses(
      store.updateMember({ ...before.members[0], status: "suspended" }),
      "所有者",
    );
    expect(store.getSnapshot()).toBe(before);
    store.setActor(ADMIN_ID);
    const member = store.getSnapshot().members.find((m) => m.id === MEMBER_ID)!;
    await refuses(store.updateMember({ ...member, role: "admin" }), "角色");
    expect(
      store.getSnapshot().members.find((m) => m.id === MEMBER_ID)?.role,
    ).toBe("member");
  });
  it("rejects a departmental cycle and deletion with member references without partial changes", async () => {
    const store = create(),
      before = store.getSnapshot();
    await refuses(
      store.saveDepartment({ ...before.departments[0], parent: "research" }),
      "子部门",
    );
    expect(store.getSnapshot()).toBe(before);
    await refuses(store.deleteDepartment("engineering"), "子部门或成员");
    expect(store.getSnapshot()).toBe(before);
    const member = before.members.find((m) => m.id === MEMBER_ID)!;
    await refuses(
      store.updateMember({ ...member, primary: "missing" }),
      "主部门",
    );
    expect(store.getSnapshot()).toBe(before);
  });
  it("does not accept a revoked invitation or overwrite active members", async () => {
    const store = create();
    await commit(store.resolveInvitation("invite-1", "revoked"));
    const before = store.getSnapshot();
    await refuses(store.resolveInvitation("invite-1", "accepted"), "已处理");
    expect(store.getSnapshot()).toBe(before);
    await refuses(store.invite("owner@example.invalid", "member"), "已经存在");
  });
  it("keeps a captured actor from gaining permission through an identity switch", async () => {
    const store = create();
    store.setActor(MEMBER_ID);
    const pending = store.saveSite({
      ...store.getSnapshot().site,
      title: "越权标题",
    });
    store.setActor(OWNER_ID);
    await refuses(pending, "所有者");
    expect(store.getSnapshot().site.title).toBe("Knowledge Lab");
  });
  it("preflights all attachments before bulk deletion", async () => {
    const store = create(),
      before = store.getSnapshot();
    await refuses(store.deleteAssets(["asset-other", "asset-cover"]), "引用");
    expect(store.getSnapshot()).toBe(before);
  });

  it("rejects oversized batches before reserving any files", () => {
    const store = create(),
      file = new File(["small"], "too-large.zip");
    Object.defineProperty(file, "size", { value: 21 * 1048576 });
    const before = store.getSnapshot();
    expect(() => store.addFiles([new File(["ok"], "notes.md"), file])).toThrow(
      "容量",
    );
    expect(store.getSnapshot()).toBe(before);
  });
  it("handles metadata-only archives, cancellation and manual upload retry", async () => {
    const store = create();
    store.addFiles([new File(["data"], "materials.zip")]);
    const id = store.getSnapshot().assets[0].id;
    store.cancelUpload(id);
    await vi.advanceTimersByTimeAsync(1000);
    expect(store.getSnapshot().assets[0].status).toBe("cancelled");
    store.retryUpload(id);
    await vi.advanceTimersByTimeAsync(1000);
    expect(store.getSnapshot().assets[0]).toMatchObject({
      kind: "archive",
      status: "ready",
      visibility: "private",
      preview: undefined,
    });
  });
  it("releases raster previews and ignores completion from a cancelled upload generation", async () => {
    const createURL = vi.fn(() => "blob:demo-image"),
      revokeURL = vi.fn();
    const NativeURL = URL;
    vi.stubGlobal(
      "URL",
      class extends NativeURL {
        static createObjectURL = createURL;
        static revokeObjectURL = revokeURL;
      },
    );
    const store = create(),
      file = new File(["png"], "image.png", { type: "image/png" });
    const resolvers: ((buffer: ArrayBuffer) => void)[] = [];
    vi.spyOn(file, "slice").mockImplementation(
      () =>
        ({
          arrayBuffer: () =>
            new Promise<ArrayBuffer>((resolve) => resolvers.push(resolve)),
        }) as Blob,
    );
    store.addFiles([file]);
    const id = store.getSnapshot().assets[0].id;
    await vi.advanceTimersByTimeAsync(850);
    store.cancelUpload(id);
    store.retryUpload(id);
    await vi.advanceTimersByTimeAsync(850);
    const bytes = Uint8Array.from([
      137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 0,
    ]).buffer;
    resolvers[0](bytes);
    await Promise.resolve();
    await Promise.resolve();
    expect(createURL).not.toHaveBeenCalled();
    resolvers[1](bytes);
    await Promise.resolve();
    await Promise.resolve();
    expect(store.getSnapshot().assets[0].preview).toBe("blob:demo-image");
    await commit(store.deleteAssets([id]));
    expect(revokeURL).toHaveBeenCalledWith("blob:demo-image");
  });
  it("keeps historical references and refuses to publish private assets", async () => {
    const store = create(),
      document = store.getSnapshot().documents[0];
    const saved = await commit(
      store.save(
        FIRST_ID,
        { ...document, body: document.body + "\n![资料](asset:asset-guide)" },
        document.revision,
      ),
    );
    const before = store.getSnapshot();
    await refuses(store.publish(FIRST_ID, saved.revision), "私有");
    expect(store.getSnapshot()).toBe(before);
    await commit(
      store.save(FIRST_ID, { ...saved, body: document.body }, saved.revision),
    );
    expect(store.references("asset-guide")).toContain(
      `历史版本：${document.title}`,
    );
    await refuses(store.deleteAssets(["asset-guide"]), "引用");
  });
  it("replies only to explicitly mentioned agents without cascading or creating tasks", async () => {
    const store = create();
    const originalTasks = store.getSnapshot().tasks.length;
    store.sendMessage("conversation-editorial", "普通讨论", []);
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().conversations[0].messages).toHaveLength(4);
    store.sendMessage("conversation-editorial", "分别提建议", [
      WRITER_ID,
      REVIEWER_ID,
    ]);
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().conversations[0].messages).toHaveLength(7);
    expect(
      store
        .getSnapshot()
        .conversations[0].messages.slice(-2)
        .every((m) => m.status === "ready"),
    ).toBe(true);
    expect(store.getSnapshot().tasks).toHaveLength(originalTasks);
  });
  it("stops one reply while preserving another agent's result", async () => {
    const store = create();
    store.sendMessage("conversation-editorial", "请回应", [
      WRITER_ID,
      REVIEWER_ID,
    ]);
    const first = store.getSnapshot().conversations[0].messages.at(-2)!;
    store.stopReply("conversation-editorial", first.id);
    await vi.runAllTimersAsync();
    const messages = store.getSnapshot().conversations[0].messages;
    expect(messages.at(-2)?.status).toBe("cancelled");
    expect(messages.at(-1)?.status).toBe("ready");
  });
  it("retains the dispatched base version and leaves stale proposals pending", async () => {
    const store = create(),
      document = store.getSnapshot().documents[0];
    const id = store.createTask(taskInput);
    await commit(
      store.save(
        FIRST_ID,
        { ...document, body: "后来的人类编辑" },
        document.revision,
      ),
    );
    await vi.runAllTimersAsync();
    const proposal = store.getSnapshot().proposals[FIRST_ID][0];
    expect(store.getSnapshot().runs.find((t) => t.taskId === id)?.status).toBe(
      "succeeded",
    );
    expect(proposal.base_revision).toBe(document.revision);
    expect(proposal.body).toContain(document.body);
    expect(proposal.body).not.toContain("后来的人类编辑");
    await refuses(store.review(FIRST_ID, proposal.id, "accept"), "过期");
    expect(store.getSnapshot().proposals[FIRST_ID][0].status).toBe("pending");
    expect(store.getSnapshot().published[FIRST_ID].body).not.toContain(
      taskInput.instruction,
    );
  });
  it("does not produce side effects after cancellation or permission revocation", async () => {
    const store = create(),
      before = store.getSnapshot().proposals[FIRST_ID].length;
    const cancelled = store.createTask(taskInput);
    store.cancelTask(cancelled);
    const stopped = store.createTask(taskInput);
    const agent = store.getSnapshot().members.find((m) => m.id === WRITER_ID)!;
    await commit(store.updateMember({ ...agent, status: "suspended" }));
    await vi.runAllTimersAsync();
    expect(
      store.getSnapshot().runs.find((t) => t.taskId === cancelled)?.status,
    ).toBe("cancelled");
    expect(
      store.getSnapshot().runs.find((t) => t.taskId === stopped)?.status,
    ).toBe("blocked");
    expect(store.getSnapshot().proposals[FIRST_ID]).toHaveLength(before);
    expect(() => store.createTask(taskInput)).toThrow("停用");
  });
  it("creates unpublished agent drafts and protects completed tasks from retry", async () => {
    const store = create(),
      id = store.createTask({ ...taskInput, document: "", mode: "edit" });
    await vi.runAllTimersAsync();
    const task = store.getSnapshot().runs.find((t) => t.taskId === id)!;
    expect(
      store.getSnapshot().documents.find((a) => a.id === task.result),
    ).toMatchObject({
      owner_id: OWNER_ID,
      edited_by: WRITER_ID,
      published_revision: 0,
    });
    expect(store.getSnapshot().published[task.result!]).toBeUndefined();
    expect(() => store.retryTask(id)).toThrow("不能重试");
  });
  it("rechecks Agent status and resets handover state on manual retry", async () => {
    const store = create(),
      id = store.createTask(taskInput),
      agent = store.getSnapshot().members.find((m) => m.id === WRITER_ID)!;
    await commit(store.updateMember({ ...agent, status: "suspended" }));
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().runs.find((r) => r.taskId === id)?.status).toBe(
      "blocked",
    );
    await commit(store.updateMember({ ...agent, status: "active" }));
    store.cancelTask(id, true);
    store.retryTask(id);
    expect(
      store.getSnapshot().runs.find((r) => r.taskId === id)?.takenOver,
    ).toBeUndefined();
    store.cancelTask(id);
  });

  it("bounds concurrent runs and rejects a full queue", async () => {
    const store = create();
    for (let i = 0; i < 20; i++)
      store.createTask({ ...taskInput, title: `任务 ${i}` });
    expect(
      store.getSnapshot().runs.filter((t) => t.status === "running"),
    ).toHaveLength(2);
    expect(() => store.createTask(taskInput)).toThrow("队列已满");
    store.dispose();
    await vi.runAllTimersAsync();
    expect(store.getSnapshot().proposals[FIRST_ID]).toHaveLength(4);
  });
  it("refuses a private brand image and updates only after a successful settings save", async () => {
    const store = create(),
      before = store.getSnapshot();
    await refuses(
      store.saveSite({ ...before.site, logo: "asset-guide" }),
      "品牌图片",
    );
    expect(store.getSnapshot()).toBe(before);
    await commit(
      store.saveSite({
        ...before.site,
        title: "团队知识库",
        color: "#FACC15",
        logo: "asset-logo",
      }),
    );
    expect(store.getSnapshot().site.title).toBe("团队知识库");
    await refuses(
      store.updateAssets(["asset-logo"], { visibility: "private" }),
      "正在引用",
    );
  });
});
