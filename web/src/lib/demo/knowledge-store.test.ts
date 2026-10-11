import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DemoStore } from "./store";
import { FIRST_ID, OWNER_ID } from "./fixtures";
import { ADMIN_ID, MEMBER_ID, WRITER_ID } from "./workspace-fixtures";
import { memoryDocumentId } from "./knowledge-fixtures";
import type { KnowledgeCandidate } from "./types";
const stores: DemoStore[] = [];
function create() {
  const s = new DemoStore();
  stores.push(s);
  return s;
}
async function commit<T>(p: Promise<T>) {
  await vi.advanceTimersByTimeAsync(600);
  return p;
}
async function refuses(p: Promise<unknown>, message: string) {
  await Promise.all([
    expect(p).rejects.toThrow(message),
    vi.advanceTimersByTimeAsync(600),
  ]);
}
async function extract(
  s: DemoStore,
  mode: "normal" | "conflict" | "duplicate" | "unknown" = "normal",
  group = "conversation-editorial",
) {
  s.extractGroup(group, "manual", mode);
  await vi.advanceTimersByTimeAsync(1000);
  return s.getSnapshot().candidates[0];
}
function values(c: KnowledgeCandidate) {
  return {
    domainId: c.domainId,
    conclusion: c.conclusion,
    evidence: c.evidence,
    scope: c.scope,
    example: c.example,
    questions: [],
    format: c.format,
  };
}
describe("source-aware groups and continuously upgraded knowledge", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    stores.splice(0).forEach((s) => s.dispose());
    vi.useRealTimers();
  });
  it("includes private prior knowledge as provenance and never reads it into a member's own extraction", async () => {
    const s = create(),
      ownerCandidate = await extract(s);
    expect(
      ownerCandidate.sources[0].references.some(
        (r) => r.id === memoryDocumentId,
      ),
    ).toBe(true);
    s.setActor(MEMBER_ID);
    expect(s.canViewCandidate(ownerCandidate)).toBe(false);
    s.sendMessage("conversation-editorial", "发布必须记录版本。", []);
    const own = await extract(s);
    expect(own.questions).toEqual([]);
    expect(
      own.sources[0].references.some((r) => r.id === memoryDocumentId),
    ).toBe(false);
    expect(s.canViewCandidate(own)).toBe(true);
    expect(() => s.applyCandidate(own.id, values(own))).toThrow("维护权限");
  });
  it("protects group owners, permits administrators and forbids a regular member editing another group", async () => {
    const s = create(),
      c = s.getSnapshot().conversations[0];
    s.setActor(MEMBER_ID);
    await refuses(s.saveConversation({ ...c, name: "越权群" }), "群主");
    s.setActor(OWNER_ID);
    await refuses(
      s.saveConversation({
        ...c,
        members: c.members.filter((id) => id !== OWNER_ID),
      }),
      "群主",
    );
    await commit(
      s.saveConversation({ ...c, announcement: "明确的群公告", avatar: "📘" }),
    );
    expect(s.getSnapshot().conversations[0].announcement).toBe("明确的群公告");
  });
  it("pins message references and checks current resource permission without widening access", async () => {
    const s = create();
    s.sendMessage(
      "conversation-editorial",
      "",
      [],
      [{ kind: "file", id: "asset-logo" }],
    );
    const m = s.getSnapshot().conversations[0].messages.at(-1)!;
    expect(m.references?.[0]).toEqual({ kind: "file", id: "asset-logo" });
    await commit(s.updateAssets(["asset-logo"], { visibility: "private" }));
    s.setActor(MEMBER_ID);
    expect(s.canReadReference(m.references![0])).toBe(false);
    expect(() =>
      s.sendMessage("conversation-editorial", "引用", [], m.references),
    ).toThrow("引用资源");
    s.setActor(OWNER_ID);
    await refuses(s.deleteAssets(["asset-logo"]), "引用");
  });
  it("deduplicates ranges and serializes extraction per group while allowing retry after failure", async () => {
    const s = create(),
      id = s.extractGroup("conversation-editorial", "quiet");
    expect(s.extractGroup("conversation-editorial", "manual")).toBe(id);
    await vi.advanceTimersByTimeAsync(1000);
    expect(s.getSnapshot().candidates).toHaveLength(1);
    expect(() => s.extractGroup("conversation-editorial", "manual")).toThrow(
      "尚未处理",
    );
    s.sendMessage("conversation-editorial", "发布需要验证版本。", []);
    s.extractGroup("conversation-editorial", "manual");
    s.setScenario("failure");
    await vi.advanceTimersByTimeAsync(1000);
    expect(s.getSnapshot().extractions[0].status).toBe("failed");
    s.setScenario("normal");
    s.extractGroup("conversation-editorial", "manual");
    await vi.advanceTimersByTimeAsync(1000);
    expect(s.getSnapshot().extractions[0].status).toBe("succeeded");
  });
  it("keeps conflicting and unclassified results pending without creating domains or overwriting documents", async () => {
    const s = create(),
      before = s
        .getSnapshot()
        .documents.find((d) => d.id === memoryDocumentId)!,
      count = s.getSnapshot().domains.length,
      c = await extract(s, "conflict");
    expect(c.status).toBe("pending");
    expect(() => s.applyCandidate(c.id)).toThrow("人工");
    s.sendMessage("conversation-editorial", "新领域探索。", []);
    const unknown = await extract(s, "unknown");
    expect(unknown.domainId).toBe("");
    expect(s.getSnapshot().domains).toHaveLength(count);
    expect(
      s.getSnapshot().documents.find((d) => d.id === memoryDocumentId),
    ).toBe(before);
  });
  it("updates a stable knowledge identity across groups and retains fragments, sources and histories", async () => {
    const s = create(),
      c = await extract(s);
    s.applyCandidate(c.id, values(c));
    const original = s.getSnapshot().knowledge[0];
    expect(original.versions).toHaveLength(2);
    expect(original.versions[1].fragments).toHaveLength(1);
    await commit(
      s.saveConversation({
        id: "release",
        name: "发布群",
        members: [OWNER_ID, ADMIN_ID],
        document: "",
        files: [],
      }),
    );
    s.sendMessage("release", "文档发布规范：必须检查素材公开权限。", []);
    const another = await extract(s, "normal", "release");
    s.applyCandidate(another.id, values(another));
    expect(s.getSnapshot().knowledge[0].id).toBe(original.id);
    expect(s.getSnapshot().knowledge[0].versions).toHaveLength(3);
    expect(s.getSnapshot().knowledge[0].versions[2].sources).toHaveLength(2);
    expect(s.getSnapshot().domains).toHaveLength(2);
  });
  it("adds only provenance for a repeated conclusion and merges equal pending candidates", async () => {
    const s = create(),
      c = await extract(s, "duplicate");
    s.applyCandidate(c.id, values(c));
    expect(s.getSnapshot().knowledge[0].versions).toHaveLength(1);
    s.sendMessage("conversation-editorial", "发布需要确认。", []);
    const a = await extract(s);
    s.sendMessage("conversation-editorial", "发布需要确认。", []);
    const b = await extract(s);
    s.mergeCandidates(a.id, b.id);
    expect(s.getSnapshot().candidates.find((c) => c.id === b.id)?.status).toBe(
      "merged",
    );
    expect(
      s.getSnapshot().candidates.find((c) => c.id === a.id)?.sources[0]
        .messageIds,
    ).toHaveLength(2);
  });
  it("honors review, knowledge-only and fully automatic policies without double-committing knowledge during Skill approval", async () => {
    const s = create(),
      c = await extract(s);
    s.applyCandidate(c.id, values(c));
    const domain = s.getSnapshot().domains.find((d) => d.id === "publishing")!;
    await commit(s.saveDomain({ ...domain, policy: "knowledge" }));
    s.sendMessage("conversation-editorial", "发布必须检查基础版本。", []);
    const next = await extract(s);
    expect(next.knowledgeApplied).toBe(true);
    expect(next.status).toBe("pending");
    const count = s.getSnapshot().knowledge[0].versions.length;
    s.applyCandidate(next.id, values(next));
    expect(s.getSnapshot().knowledge[0].versions).toHaveLength(count);
    expect(s.getSnapshot().candidates[0].status).toBe("accepted");
    await commit(
      s.saveDomain({
        ...s.getSnapshot().domains.find((d) => d.id === "publishing")!,
        policy: "automatic",
      }),
    );
    s.sendMessage("conversation-editorial", "发布必须保留审核依据。", []);
    await extract(s);
    expect(s.getSnapshot().candidates[0].status).toBe("accepted");
    expect(s.getSnapshot().knowledge[0].versions.length).toBe(count + 1);
  });
  it("preserves stale candidates and performs no partial Document or Skill update", async () => {
    const s = create(),
      c = await extract(s),
      doc = s.getSnapshot().documents.find((d) => d.id === memoryDocumentId)!;
    await commit(
      s.save(doc.id, { ...doc, body: "人类先修改文档。" }, doc.revision),
    );
    const before = s.getSnapshot();
    expect(() => s.applyCandidate(c.id, values(c))).toThrow("基础版本");
    expect(s.getSnapshot()).toBe(before);
    s.rebaseCandidate(c.id);
    s.applyCandidate(c.id, values(c));
    expect(s.getSnapshot().candidates[0].status).toBe("accepted");
  });
  it("blocks incompatible source audiences and hides derived documents, knowledge and Skills after source access revocation", async () => {
    const s = create();
    await commit(
      s.saveConversation({
        id: "restricted",
        name: "限制群",
        members: [OWNER_ID],
        document: "",
        files: [],
      }),
    );
    s.sendMessage("restricted", "文档发布规范：发布需要审批。", []);
    const c = await extract(s, "normal", "restricted"),
      before = s.getSnapshot();
    expect(() => s.applyCandidate(c.id, values(c))).toThrow("权限");
    expect(s.getSnapshot()).toBe(before);
    const initial = s
      .getSnapshot()
      .conversations.find((c) => c.id === "conversation-editorial")!;
    await commit(
      s.saveConversation({
        ...initial,
        members: initial.members.filter((id) => id !== ADMIN_ID),
      }),
    );
    s.setActor(ADMIN_ID);
    expect(
      s.canReadDocument(
        s.getSnapshot().documents.find((d) => d.id === memoryDocumentId)!,
      ),
    ).toBe(false);
    expect(s.canViewKnowledge("knowledge-publishing")).toBe(false);
    expect(s.canViewSkill("publishing-check")).toBe(false);
  });
  it("keeps Skill versions pinned during running tasks and blocks later use after disabling", async () => {
    const s = create(),
      profile = s.getSnapshot().agents.find((a) => a.id === WRITER_ID)!;
    await commit(
      s.saveAgent(
        {
          ...profile,
          skills: [...profile.skills, "publishing-check"],
          documents: [...profile.documents, memoryDocumentId],
        },
        "写作助手",
      ),
    );
    const task = s.createTask({
      title: "使用发布 Skill",
      instruction: "检查发布规则。",
      agent: WRITER_ID,
      document: FIRST_ID,
      conversation: "",
      files: [],
      skill: "publishing-check",
    });
    const pinned = s
      .getSnapshot()
      .runs.find((r) => r.taskId === task)!.skillSnapshot!;
    expect(pinned.version).toBe(1);
    const skill = s
      .getSnapshot()
      .skills.find((s) => s.id === "publishing-check")!;
    await commit(
      s.saveSkill({ ...skill, instruction: "新版流程" }, [
        "knowledge-publishing",
      ]),
    );
    expect(
      s.getSnapshot().runs.find((r) => r.taskId === task)?.skillSnapshot,
    ).toEqual(pinned);
    s.setSkillStatus(skill.id, "disabled");
    await vi.advanceTimersByTimeAsync(2000);
    expect(s.getSnapshot().runs.find((r) => r.taskId === task)?.status).toBe(
      "blocked",
    );
    expect(
      s.getSnapshot().documents.find((d) => d.id === FIRST_ID)?.revision,
    ).toBe(23);
  });
  it("keeps feedback, restores as new versions, supports multiple Skills and protects aliases and built-ins", async () => {
    const s = create(),
      c = await extract(s);
    s.applyCandidate(c.id, values(c));
    s.feedbackKnowledge("knowledge-publishing", false, "发布需要两人复核。");
    expect(s.getSnapshot().candidates[0].change).toBe("correction");
    s.restoreKnowledge("knowledge-publishing", 1);
    expect(s.getSnapshot().knowledge[0].versions.at(-1)?.version).toBe(3);
    s.restoreSkill("publishing-check", 1);
    expect(
      s.getSnapshot().skills.find((s) => s.id === "publishing-check")?.version,
    ).toBe(4);
    await commit(
      s.saveSkill(
        {
          id: "extra-check",
          name: "另一套检查",
          description: "复核资料",
          instruction: "先核对来源。",
          domainId: "publishing",
          version: 0,
        },
        ["knowledge-publishing"],
      ),
    );
    expect(
      s.getSnapshot().skills.filter((s) => s.domainId === "publishing"),
    ).toHaveLength(2);
    await refuses(
      s.saveDomain({
        ...s.getSnapshot().domains.find((d) => d.id === "assets")!,
        aliases: ["发布"],
      }),
      "冲突",
    );
    expect(() => s.setSkillStatus("writing", "disabled")).toThrow("内置");
  });
  it("pins site URL versions, separates external information and hides inaccessible links", () => {
    const store = create(),
      origin = "http://127.0.0.1:3000";
    const found = store.messageLinks(
      origin + "/docs/knowledge-in-motion https://example.com/research",
      origin,
    );
    expect(found.references[0]).toMatchObject({
      kind: "document",
      id: FIRST_ID,
      version: 18,
    });
    expect(found.links).toEqual([
      { url: "https://example.com/research", internal: false },
    ]);
    expect(
      store.messageLinks(origin + "/docs/%E0%A4", origin).references,
    ).toHaveLength(0);
    store.getSnapshot().documents.find((d) => d.id === FIRST_ID)!.visibility =
      "private";
    store.setActor(MEMBER_ID);
    expect(
      store.messageLinks(origin + "/workspace/documents/" + FIRST_ID, origin)
        .references,
    ).toHaveLength(0);
    expect(
      store.messageLinks(origin + "/workspace/documents/" + FIRST_ID, origin)
        .links[0].internal,
    ).toBe(true);
  });
  it("stores uploads under stable group directories and restores failed reservations", () => {
    const store = create(),
      group = "conversation-editorial";
    const first = store.addGroupFiles(group, [
      new File(["notes"], "discussion.txt", { type: "text/plain" }),
    ]);
    const asset = store.getSnapshot().assets.find((a) => a.id === first[0].id)!;
    expect(store.directoryPath(asset.folder)).toBe(
      "/attachment/群聊媒体/conversation-editorial/",
    );
    const folders = store.getSnapshot().folders;
    expect(() =>
      store.addGroupFiles(
        group,
        Array.from({ length: 31 }, (_, i) => new File(["x"], i + ".txt")),
      ),
    ).toThrow("容量");
    expect(store.getSnapshot().folders).toEqual(folders);
    const second = store.addGroupFiles(group, [new File(["more"], "next.txt")]);
    expect(
      store.getSnapshot().assets.find((a) => a.id === second[0].id)!.folder,
    ).toBe(asset.folder);
  });
});
