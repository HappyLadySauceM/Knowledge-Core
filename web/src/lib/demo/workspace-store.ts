import type {
  Agent,
  Folder,
  Document,
  Asset,
  AssetKind,
  Conversation,
  DemoState,
  Department,
  Invitation,
  Member,
  SiteSettings,
  KnowledgeSource,
  ResourceReference,
} from "./types";
import { assetReferences } from "./assets";
import {
  assertNamespace,
  folderPath,
  managedDirectory,
  validEntryName,
} from "./directories";

export const assetKinds: Record<AssetKind, string> = {
  image: "图片",
  document: "文档附件",
  archive: "压缩包",
  other: "其他",
};
export function sizeLabel(bytes: number) {
  return bytes >= 1048576
    ? `${(bytes / 1048576).toFixed(1)} MiB`
    : `${(bytes / 1024).toFixed(1)} KiB`;
}
export function fileKind(name: string): AssetKind {
  if (/\.(png|jpe?g|gif|webp)$/i.test(name)) return "image";
  if (/\.(pdf|docx?|xlsx?|pptx?|txt|md|csv|odt)$/i.test(name))
    return "document";
  if (/\.(zip|rar|7z|tar|gz|bz2|xz)$/i.test(name)) return "archive";
  return "other";
}
export function assetIDs(body: string): string[] {
  return [
    ...new Set([...body.matchAll(/asset:([\w-]+)/g)].map((match) => match[1])),
  ];
}
export function primaryForeground(hex: string) {
  const channels = hex
    .slice(1)
    .match(/.{2}/g)
    ?.map((c) => {
      const s = parseInt(c, 16) / 255;
      return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    });
  if (!channels || channels.length !== 3) return "#FFFFFF";
  return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722 >
    0.179
    ? "#101216"
    : "#FFFFFF";
}
// Keep branding while deriving readable text accents against the fixed light and dark surfaces.
// 保留品牌色，同时为固定浅深色表面推导可读的文字强调色。
export function readableBrand(hex: string, dark: boolean) {
  const rgb = (hex.match(/[\da-f]{2}/gi) ?? ["25", "63", "eb"]).map((v) =>
    parseInt(v, 16),
  );
  const luminance = (values: number[]) =>
    values
      .map((v) => {
        const c = v / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      })
      .reduce((s, c, i) => s + c * [0.2126, 0.7152, 0.0722][i], 0);
  const bg = luminance(dark ? [25, 28, 34] : [247, 248, 250]);
  for (let step = 0; step <= 20; step++) {
    const color = rgb.map((c) =>
      Math.round(c + (((dark ? 255 : 0) - c) * step) / 20),
    );
    const l = luminance(color);
    if ((Math.max(l, bg) + 0.05) / (Math.min(l, bg) + 0.05) >= 4.5)
      return "#" + color.map((c) => c.toString(16).padStart(2, "0")).join("");
  }
  return dark ? "#FFFFFF" : "#101216";
}

// WorkspaceStore owns browser-only prototype commands. Delayed commands recheck captured identities; runners never call external services.
// WorkspaceStore 管理仅浏览器内的原型操作。延迟操作复核发起身份；执行器不调用外部服务。
export class WorkspaceStore {
  protected state: DemoState;
  private listeners = new Set<() => void>();
  private writing = false;
  private timers = new Map<string, ReturnType<typeof setTimeout>>();
  private localFiles = new Map<string, File>();
  private disposed = false;
  private replacementJobs = new Map<string, AbortController>();
  private uploadGenerations = new Map<string, number>();
  private mediaPreviews = new Map<string, string>();
  private runners: { key: string; run: () => void }[] = [];
  private active = new Set<string>();
  constructor(initial: DemoState) {
    this.state = initial;
  }
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };
  protected update(state: DemoState) {
    this.state = state;
    this.listeners.forEach((fn) => fn());
  }
  protected async write<T>(operation: () => T): Promise<T> {
    if (this.writing) throw new Error("已有操作正在执行，请稍后重试。");
    this.writing = true;
    const scenario = this.state.scenario;
    try {
      await new Promise((resolve) => setTimeout(resolve, 600));
      this.checkScenario(scenario);
      return operation();
    } finally {
      this.writing = false;
    }
  }
  protected checkScenario(scenario = this.state.scenario) {
    if (scenario === "forbidden")
      throw new Error("当前演示身份无权执行此操作。");
    if (scenario === "failure")
      throw new Error("演示请求失败，请重试；输入仍保留。");
    if (scenario === "conflict")
      throw new Error("版本或记录已经变化，请核对最新状态；输入仍保留。");
  }
  actor(id = this.state.actorId): Member {
    const actor = this.state.members.find(
      (m) => m.id === id && m.status === "active",
    );
    if (!actor) throw new Error("成员已停用或移除。");
    return actor;
  }
  canManage() {
    try {
      return this.actor().role !== "member";
    } catch {
      return false;
    }
  }
  canReadAsset(asset: Asset, actorId = this.state.actorId): boolean {
    const actor = this.state.members.find(
      (m) => m.id === actorId && m.status === "active",
    );
    if (!actor) return false;
    let folder = this.state.folders.find((f) => f.id === asset.folder);
    while (folder) {
      if (
        folder.conversation &&
        !this.state.conversations.some(
          (c) => c.id === folder!.conversation && c.members.includes(actorId),
        )
      )
        return false;
      folder = this.state.folders.find((f) => f.id === folder!.parent);
    }
    if (actor.kind === "agent")
      return (
        this.state.agents
          .find((a) => a.id === actorId)
          ?.files.includes(asset.id) ?? false
      );
    return (
      asset.visibility === "public" ||
      asset.owner === actor.id ||
      actor.role !== "member"
    );
  }
  canReadDocument(
    document: Document,
    actorId = this.state.actorId,
    seen = new Set<string>(),
  ): boolean {
    const actor = this.state.members.find(
      (m) => m.id === actorId && m.status === "active",
    );
    if (!actor) return false;
    const allowed =
      actor.kind === "agent"
        ? Boolean(
            this.state.agents
              .find((a) => a.id === actorId)
              ?.documents.includes(document.id),
          )
        : actor.role !== "member" ||
          document.owner_id === actor.id ||
          document.visibility === "organization";
    if (!allowed) return false;
    if (seen.has(document.id)) return true;
    const visited = new Set(seen);
    visited.add(document.id);
    return (
      !document.memorySources ||
      this.canReadSources(document.memorySources, actorId, visited)
    );
  }
  canReadSources(
    sources: KnowledgeSource[],
    actor = this.state.actorId,
    seen = new Set<string>(),
  ): boolean {
    if (
      !this.state.members.some((m) => m.id === actor && m.status === "active")
    )
      return false;
    return sources.every(
      (source) =>
        this.state.conversations.some(
          (c) =>
            c.id === source.groupId &&
            c.members.includes(actor) &&
            source.messageIds.every((id) =>
              c.messages.some((m) => m.id === id),
            ),
        ) &&
        source.references.every((r) => this.canReadReference(r, actor, seen)),
    );
  }
  canReadReference(
    ref: ResourceReference,
    actor = this.state.actorId,
    seen = new Set<string>(),
  ): boolean {
    if (ref.kind === "file") {
      const a = this.state.assets.find((a) => a.id === ref.id);
      return Boolean(a && this.canReadAsset(a, actor) && a.status === "ready");
    }
    const d = this.state.documents.find((d) => d.id === ref.id);
    return Boolean(
      d &&
      this.canReadDocument(d, actor, seen) &&
      this.state.revisions[d.id]?.some((v) => v.revision === ref.version),
    );
  }
  canReadKnowledge(
    id: string,
    actor = this.state.actorId,
    version?: number,
  ): boolean {
    const entry = this.state.knowledge.find((k) => k.id === id),
      v = entry?.versions.find(
        (v) => v.version === (version ?? entry.versions.at(-1)?.version),
      ),
      doc =
        entry && this.state.documents.find((d) => d.id === entry.documentId);
    return Boolean(
      entry?.status === "active" &&
      !this.state.domains.find((d) => d.id === entry.domainId)?.archived &&
      v &&
      doc &&
      this.canReadDocument(doc, actor) &&
      this.canReadSources(v.sources, actor),
    );
  }
  canViewKnowledge(
    id: string,
    actor = this.state.actorId,
    version?: number,
  ): boolean {
    const k = this.state.knowledge.find((k) => k.id === id),
      v = k?.versions.find(
        (v) => v.version === (version ?? k.versions.at(-1)?.version),
      ),
      d = k && this.state.documents.find((d) => d.id === k.documentId);
    return Boolean(
      k &&
      v &&
      d &&
      this.canReadDocument(d, actor) &&
      this.canReadSources(v.sources, actor),
    );
  }
  canViewSkill(
    id: string,
    actor = this.state.actorId,
    version?: number,
  ): boolean {
    const s = this.state.skills.find((s) => s.id === id),
      v = s?.versions.find((v) => v.version === (version ?? s.version));
    return Boolean(
      v &&
      this.state.members.some((m) => m.id === actor && m.status === "active") &&
      v.knowledge.every((k) => this.canViewKnowledge(k.id, actor, k.version)),
    );
  }
  canUseSkill(
    id: string,
    actor = this.state.actorId,
    version?: number,
  ): boolean {
    if (
      !this.state.members.some((m) => m.id === actor && m.status === "active")
    )
      return false;
    const skill = this.state.skills.find((s) => s.id === id),
      v = skill?.versions.find((v) => v.version === (version ?? skill.version));
    return Boolean(
      skill?.status === "active" &&
      (!skill.domainId ||
        !this.state.domains.find((d) => d.id === skill.domainId)?.archived) &&
      v &&
      v.knowledge.every((k) => this.canReadKnowledge(k.id, actor, k.version)),
    );
  }
  memoryCitations(
    actor: string,
  ): NonNullable<import("./types").Message["citations"]> {
    const agent = this.state.agents.find((a) => a.id === actor);
    return [
      ...this.state.knowledge
        .filter((k) => this.canReadKnowledge(k.id, actor))
        .slice(0, 3)
        .map((k) => ({
          kind: "knowledge" as const,
          id: k.id,
          version: k.versions.at(-1)!.version,
        })),
      ...this.state.skills
        .filter(
          (s) => agent?.skills.includes(s.id) && this.canUseSkill(s.id, actor),
        )
        .slice(0, 3)
        .map((s) => ({ kind: "skill" as const, id: s.id, version: s.version })),
    ];
  }
  canManageGroup(c: Conversation, actor = this.state.actorId) {
    const m = this.state.members.find(
      (m) => m.id === actor && m.status === "active",
    );
    return Boolean(
      m?.kind === "human" &&
      (m.role !== "member" || (c.owner ?? c.members[0]) === actor),
    );
  }
  markGroupRead(id: string) {
    const c = this.conversation(id, this.state.actorId);
    const count = c.messages.filter((m) => m.status === "ready").length;
    if (c.readBy?.[this.state.actorId] === count) return;
    this.update({
      ...this.state,
      conversations: this.state.conversations.map((v) =>
        v.id === id
          ? {
              ...v,
              readBy: { ...v.readBy, [this.state.actorId]: count },
            }
          : v,
      ),
    });
  }
  setDirectoryExpansion(open: string[], closed: string[]) {
    this.update({ ...this.state, directoryUI: { open, closed } });
  }
  protected requireDocument(id: string, actorId: string, publish = false) {
    const document = this.state.documents.find((a) => a.id === id);
    const actor = this.actor(actorId);
    if (
      !document ||
      !this.canReadDocument(document, actorId) ||
      actor.kind !== "human" ||
      (publish && actor.role === "member" && document.owner_id !== actorId)
    )
      throw new Error("当前身份无权操作此文档。");
    return document;
  }
  protected assertPublicAssets(body: string) {
    for (const reference of assetReferences(body)) {
      const asset = this.state.assets.find((a) => a.id === reference.id);
      if (!asset || asset.status !== "ready" || asset.visibility !== "public")
        throw new Error("文档引用了私有或不可用素材，请先明确公开素材。");
    }
  }
  setActor(id: string) {
    const actor = this.actor(id);
    if (actor.kind !== "human") throw new Error("演示身份必须是人类成员。");
    this.update({ ...this.state, actorId: id });
  }
  private manage(id: string, target?: Member) {
    const actor = this.actor(id);
    if (
      actor.kind !== "human" ||
      actor.role === "member" ||
      target?.role === "owner" ||
      (actor.role === "admin" && target && target.role !== "member")
    )
      throw new Error("当前角色不能管理这个目标；所有者受保护。");
    return actor;
  }
  updateMember(member: Member) {
    const actor = this.state.actorId;
    return this.write(() => {
      const old = this.state.members.find((m) => m.id === member.id);
      if (!old) throw new Error("成员不存在。");
      const manager = this.manage(actor, old);
      if (
        member.role === "owner" ||
        (manager.role === "admin" && member.role !== "member")
      )
        throw new Error("不能授予此角色。");
      const ids = [...new Set(member.departments)];
      if (
        ids.some((id) => !this.state.departments.some((d) => d.id === id)) ||
        (ids.length ? !ids.includes(member.primary) : Boolean(member.primary))
      )
        throw new Error("请选择有效部门及其中一个主部门。");
      const saved = {
        ...old,
        role: member.role,
        status: member.status,
        departments: member.status === "removed" ? [] : ids,
        primary: member.status === "removed" ? "" : member.primary,
      };
      this.update({
        ...this.state,
        members: this.state.members.map((m) => (m.id === old.id ? saved : m)),
      });
    });
  }
  saveDepartment(input: Department) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.manage(actor);
      if (!input.name.trim()) throw new Error("部门名称不能为空。");
      const visited = new Set([input.id]);
      let parent = input.parent;
      while (parent) {
        if (visited.has(parent)) throw new Error("不能移入自身或子部门。");
        visited.add(parent);
        const p = this.state.departments.find((d) => d.id === parent);
        if (!p) throw new Error("父部门不存在。");
        parent = p.parent;
      }
      const saved = { ...input, name: input.name.trim() };
      this.update({
        ...this.state,
        departments: this.state.departments.some((d) => d.id === input.id)
          ? this.state.departments.map((d) => (d.id === input.id ? saved : d))
          : [...this.state.departments, saved],
      });
    });
  }
  deleteDepartment(id: string) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.manage(actor);
      if (
        this.state.departments.some((d) => d.parent === id) ||
        this.state.members.some((m) => m.departments.includes(id))
      )
        throw new Error("部门仍有子部门或成员，不能删除。");
      this.update({
        ...this.state,
        departments: this.state.departments.filter((d) => d.id !== id),
      });
    });
  }
  invite(email: string, role: Invitation["role"]) {
    const actor = this.state.actorId;
    return this.write(() => {
      const m = this.manage(actor);
      if (m.role === "admin" && role !== "member")
        throw new Error("管理员只能邀请普通成员。");
      const value = email.trim().toLowerCase();
      if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value))
        throw new Error("请填写有效邮箱。");
      if (
        this.state.members.some(
          (m) => m.email === value && m.status !== "removed",
        ) ||
        this.state.invitations.some(
          (i) => i.email === value && i.status === "pending",
        )
      )
        throw new Error("成员或待接受邀请已经存在。");
      this.update({
        ...this.state,
        invitations: [
          { id: crypto.randomUUID(), email: value, role, status: "pending" },
          ...this.state.invitations,
        ],
      });
    });
  }
  resolveInvitation(id: string, status: "accepted" | "revoked") {
    const actor = this.state.actorId;
    return this.write(() => {
      const manager = this.manage(actor),
        invite = this.state.invitations.find((i) => i.id === id);
      if (!invite || invite.status !== "pending")
        throw new Error("邀请已处理或过期。");
      if (manager.role === "admin" && invite.role !== "member")
        throw new Error("不能处理管理员邀请。");
      const old = this.state.members.find((m) => m.email === invite.email);
      if (status === "accepted" && old && old.status !== "removed")
        throw new Error("不能用邀请覆盖现有成员。");
      const member: Member = {
        id: old?.id ?? crypto.randomUUID(),
        name: invite.email.split("@")[0],
        email: invite.email,
        kind: "human",
        role: invite.role,
        status: "active",
        departments: [],
        primary: "",
      };
      this.update({
        ...this.state,
        invitations: this.state.invitations.map((i) =>
          i.id === id ? { ...i, status } : i,
        ),
        members:
          status === "accepted"
            ? [...this.state.members.filter((m) => m.id !== member.id), member]
            : this.state.members,
      });
    });
  }
  references(id: string): string[] {
    const refs: string[] = [];
    const contains = (body: string) => assetIDs(body).includes(id);
    for (const document of this.state.documents) {
      const label = this.canReadDocument(document)
        ? document.title
        : "不可访问文档";
      if (contains(document.body)) refs.push(`草稿：${label}`);
      if (
        this.state.published[document.id] &&
        contains(this.state.published[document.id].body)
      )
        refs.push(`发布版本：${label}`);
      if (this.state.revisions[document.id]?.some((r) => contains(r.body)))
        refs.push(`历史版本：${label}`);
      if (this.state.proposals[document.id]?.some((p) => contains(p.body)))
        refs.push(`修改提案：${label}`);
    }
    if (this.state.site.logo === id) refs.push("站点 Logo");
    if (this.state.site.shareImage === id) refs.push("站点分享图片");
    if (this.state.conversations.some((c) => c.files.includes(id)))
      refs.push("协作会话素材");
    if (
      this.state.conversations.some((c) =>
        c.messages.some((m) =>
          m.references?.some((r) => r.kind === "file" && r.id === id),
        ),
      )
    )
      refs.push("群聊消息引用");
    if (
      this.state.knowledge.some((k) =>
        k.versions.some((v) =>
          v.sources.some((s) =>
            s.references.some((r) => r.kind === "file" && r.id === id),
          ),
        ),
      )
    )
      refs.push("知识来源引用");
    if (
      this.state.candidates.some((c) =>
        c.sources.some((s) =>
          s.references.some((r) => r.kind === "file" && r.id === id),
        ),
      )
    )
      refs.push("提炼来源引用");
    if (this.state.tasks.some((t) => t.files.includes(id)))
      refs.push("任务素材");
    return refs;
  }
  protected asset(id: string, actor: string) {
    const asset = this.state.assets.find((a) => a.id === id);
    if (!asset || !this.canReadAsset(asset, actor))
      throw new Error("无权访问这个文件。");
    return asset;
  }
  private editAsset(id: string, actor: string) {
    const asset = this.asset(id, actor),
      m = this.actor(actor);
    if (m.role === "member" && asset.owner !== actor)
      throw new Error("只有文件所有者或管理员可修改文件。");
    return asset;
  }
  saveFolder(input: { id: string; name: string; parent: string }) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      const old = this.state.folders.find((f) => f.id === input.id);
      if (old?.kind) throw new Error("系统目录不能重命名或移动。");
      this.writableFolder(input.parent);
      const name = validEntryName(input.name);
      let parent = input.parent;
      const seen = new Set([input.id]);
      while (parent) {
        if (seen.has(parent)) throw new Error("不能移入自身或子文件夹。");
        seen.add(parent);
        const p = this.state.folders.find((f) => f.id === parent);
        if (!p) throw new Error("文件夹不存在。");
        parent = p.parent;
      }
      const folders = old
        ? this.state.folders.map((f) =>
            f.id === input.id ? { ...input, name } : f,
          )
        : [...this.state.folders, { ...input, name }];
      assertNamespace({ ...this.state, folders });
      this.update({
        ...this.state,
        folders,
      });
    });
  }
  deleteFolder(id: string) {
    return this.deleteEntries([], [id]);
  }
  updateAssets(
    ids: string[],
    changes: Partial<Pick<Asset, "name" | "folder" | "visibility">>,
  ) {
    const actor = this.state.actorId;
    return this.write(() => {
      ids.forEach((id) => this.editAsset(id, actor));
      if (changes.name !== undefined)
        changes = { ...changes, name: validEntryName(changes.name) };
      if (changes.folder !== undefined) this.writableFolder(changes.folder);
      if (
        changes.visibility === "private" &&
        ids.some((id) =>
          this.references(id).some((r) => /发布版本|站点/.test(r)),
        )
      )
        throw new Error("公开文档或站点正在引用，不能改为私有。");
      const assets = this.state.assets.map((a) =>
        ids.includes(a.id) ? { ...a, ...changes } : a,
      );
      assertNamespace({ ...this.state, assets });
      this.update({
        ...this.state,
        assets,
      });
    });
  }
  deleteAssets(ids: string[]) {
    return this.deleteEntries(ids);
  }
  directoryPath(id: string) {
    return folderPath(this.state.folders, id);
  }
  canViewFolder(id: string): boolean {
    try {
      const actor = this.actor(),
        folder = this.state.folders.find((f) => f.id === id);
      if (!folder) return !id;
      let scope: Folder | undefined = folder;
      while (scope) {
        if (
          scope.conversation &&
          !this.state.conversations.some(
            (c) => c.id === scope!.conversation && c.members.includes(actor.id),
          )
        )
          return false;
        scope = this.state.folders.find((f) => f.id === scope!.parent);
      }
      if (
        folder.agent &&
        actor.role === "member" &&
        actor.id !== folder.agent &&
        !this.state.tasks.some(
          (t) => t.agent === folder.agent && t.actor === actor.id,
        )
      )
        return false;
      if (folder.run) {
        const run = this.state.runs.find((r) => r.id === folder.run),
          task = run && this.state.tasks.find((t) => t.id === run.taskId);
        if (
          !run ||
          !task ||
          (actor.role === "member" && task.actor !== actor.id)
        )
          return false;
        if (
          task.document &&
          !this.state.documents.some(
            (d) => d.id === task.document && this.canReadDocument(d),
          )
        )
          return false;
        if (
          !run.workspace.files.every((f) =>
            this.state.assets.some(
              (a) => a.id === f.id && this.canReadAsset(a),
            ),
          )
        )
          return false;
      }
      return true;
    } catch {
      return false;
    }
  }
  private writableFolder(id: string) {
    this.actor();
    if (!this.canViewFolder(id) || managedDirectory(this.state.folders, id))
      throw new Error("目录不可写或无权访问。");
  }
  // Expand descendants for a read-only confirmation preview; mutations still recheck the current complete target set.
  // 展开后代供只读确认预览；修改时仍重新检查当前完整目标集合。
  deletionImpact(ids: string[], folderIds: string[] = []) {
    const directories = new Set(folderIds);
    for (let changed = true; changed;) {
      changed = false;
      for (const f of this.state.folders)
        if (directories.has(f.parent) && !directories.has(f.id)) {
          directories.add(f.id);
          changed = true;
        }
    }
    return {
      folders: this.state.folders.filter((f) => directories.has(f.id)),
      assets: this.state.assets.filter(
        (a) => ids.includes(a.id) || directories.has(a.folder),
      ),
    };
  }
  // Release resources only after all permissions, references and running uploads pass preflight.
  // 所有权限、引用及正在上传检查通过后，才释放资源并提交整次删除。
  deleteEntries(ids: string[], folderIds: string[] = []) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      if (
        ids.some((id) => !this.state.assets.some((a) => a.id === id)) ||
        folderIds.some((id) => !this.state.folders.some((f) => f.id === id))
      )
        throw new Error("目标已不存在。");
      const impact = this.deletionImpact(ids, folderIds);
      for (const f of impact.folders)
        if (f.kind || !this.canViewFolder(f.id))
          throw new Error("系统目录或无权访问的目录不能删除。");
      impact.assets.forEach((a) => {
        this.editAsset(a.id, actor);
        if (a.status === "uploading" || this.references(a.id).length)
          throw new Error("文件仍被引用，不能删除。");
      });
      const removed = new Set(impact.assets.map((a) => a.id));
      for (const id of removed) this.releaseAsset(id);
      this.update({
        ...this.state,
        assets: this.state.assets.filter((a) => !removed.has(a.id)),
        folders: this.state.folders.filter(
          (f) => !impact.folders.some((v) => v.id === f.id),
        ),
        agents: this.state.agents.map((a) => ({
          ...a,
          files: a.files.filter((id) => !removed.has(id)),
        })),
      });
    });
  }
  validateMove(
    ids: string[],
    folderIds: string[],
    target: string,
    actor = this.state.actorId,
  ) {
    this.actor(actor);
    this.writableFolder(target);
    ids.forEach((id) => this.editAsset(id, actor));
    for (const id of folderIds) {
      const f = this.state.folders.find((f) => f.id === id);
      if (!f || f.kind || !this.canViewFolder(id))
        throw new Error("系统目录不能移动。");
      let cursor = target;
      while (cursor) {
        if (cursor === id) throw new Error("不能移入自身或子文件夹。");
        cursor = this.state.folders.find((f) => f.id === cursor)?.parent ?? "";
      }
    }
    const folders = this.state.folders.map((f) =>
      folderIds.includes(f.id) ? { ...f, parent: target } : f,
    );
    const assets = this.state.assets.map((a) =>
      ids.includes(a.id) ? { ...a, folder: target } : a,
    );
    assertNamespace({ folders, assets });
    return { folders, assets };
  }
  moveEntries(ids: string[], folderIds: string[], target: string) {
    const actor = this.state.actorId;
    return this.write(() => {
      const next = this.validateMove(ids, folderIds, target, actor);
      this.update({ ...this.state, ...next });
    });
  }
  createTextFile(name: string, folder: string, text: string): Promise<string> {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      this.writableFolder(folder);
      name = validEntryName(name);
      if (!/\.(txt|md)$/i.test(name))
        throw new Error("新建文本附件仅支持 .txt 和 .md。");
      const size = new TextEncoder().encode(text).length;
      if (size > 1048576 || this.storageBytes() + size > 100 * 1048576)
        throw new Error("文本编辑最多 1 MiB，总计 100 MiB。");
      const asset: Asset = {
        id: crypto.randomUUID(),
        name,
        folder: folder || "documents",
        kind: "document",
        mime: name.endsWith(".md") ? "text/markdown" : "text/plain",
        size,
        owner: actor,
        visibility: "private",
        status: "ready",
        progress: 100,
        text,
      };
      const assets = [asset, ...this.state.assets];
      assertNamespace({ ...this.state, assets });
      this.update({ ...this.state, assets });
      return asset.id;
    });
  }
  editToken(id: string) {
    return this.uploadGenerations.get(id) ?? 0;
  }
  fileBody(id: string): Blob {
    const asset = this.asset(id, this.state.actorId);
    if (asset.status !== "ready") throw new Error("附件尚未就绪。");
    const file = this.localFiles.get(id);
    if (file) return file;
    if (asset.text !== undefined)
      return new Blob([asset.text], { type: asset.mime });
    throw new Error("合成附件没有正文，请上传真实文件后预览。");
  }
  async readTextFile(id: string) {
    const asset = this.asset(id, this.state.actorId),
      actor = this.state.actorId,
      token = this.editToken(id);
    if (!/\.(txt|md)$/i.test(asset.name) || asset.size > 1048576)
      throw new Error("只支持编辑 1 MiB 以内的 UTF-8 文本附件。");
    const text = new TextDecoder("utf-8", { fatal: true }).decode(
      await this.fileBody(id).arrayBuffer(),
    );
    if (actor !== this.state.actorId || token !== this.editToken(id))
      throw new Error("附件或身份已变化，请重新读取；输入仍保留。");
    this.asset(id, actor);
    return text;
  }
  // The write token protects concurrent editors without keeping file history.
  // 写入代次保护并发编辑，不保存文件历史。
  saveTextFile(id: string, text: string, expected: number): Promise<number> {
    const actor = this.state.actorId;
    return this.write(() => {
      const asset = this.editAsset(id, actor);
      if (
        asset.status !== "ready" ||
        this.editToken(id) !== expected ||
        this.replacementJobs.has(id)
      )
        throw new Error("附件内容已变化，请保留输入并重新核对。");
      if (!/\.(txt|md)$/i.test(asset.name))
        throw new Error("只支持 .txt 和 .md 文本附件。");
      const size = new TextEncoder().encode(text).length;
      if (
        size > 1048576 ||
        this.storageBytes() - asset.size + size > 100 * 1048576
      )
        throw new Error("文本编辑最多 1 MiB，总计 100 MiB。");
      this.releasePreview(id);
      this.localFiles.delete(id);
      this.uploadGenerations.set(id, expected + 1);
      this.update({
        ...this.state,
        assets: this.state.assets.map((a) =>
          a.id === id ? { ...a, text, size, preview: undefined } : a,
        ),
      });
      return expected + 1;
    });
  }
  // Reserve the entire batch before starting previews. Only recognized raster signatures receive object URLs.
  // 开始预览前预留整批容量；仅识别出栅格图片签名的文件获得对象 URL。
  addFiles(files: File[], folder: string) {
    this.actor();
    this.checkScenario(
      this.state.scenario === "failure" ? "normal" : this.state.scenario,
    );
    this.writableFolder(folder);
    if (!files.length) return;
    if (
      files.length > 30 ||
      files.some((f) => f.size > 20 * 1048576) ||
      this.storageBytes() + files.reduce((sum, f) => sum + f.size, 0) >
        100 * 1048576
    )
      throw new Error(
        "演示容量限制：每批 30 个，单文件 20 MiB，总计 100 MiB。",
      );
    const assets: Asset[] = files.map((f) => ({
      id: crypto.randomUUID(),
      name: f.name,
      kind: fileKind(f.name),
      size: f.size,
      mime: f.type || "application/octet-stream",
      folder:
        folder ||
        (fileKind(f.name) === "image"
          ? "images"
          : fileKind(f.name) === "document"
            ? "documents"
            : "attachment"),
      owner: this.state.actorId,
      visibility: "private",
      status: "uploading",
      progress: 0,
    }));
    assertNamespace({
      ...this.state,
      assets: [...assets, ...this.state.assets],
    });
    assets.forEach((a, i) => this.localFiles.set(a.id, files[i]));
    this.update({ ...this.state, assets: [...assets, ...this.state.assets] });
    assets.forEach((a) => this.upload(a.id));
  }
  private patchAsset(id: string, patch: Partial<Asset>) {
    this.update({
      ...this.state,
      assets: this.state.assets.map((a) =>
        a.id === id ? { ...a, ...patch } : a,
      ),
    });
  }
  private storageBytes() {
    return this.state.assets.reduce((sum, a) => sum + a.size, 0);
  }
  // Validate the replacement off-state, then commit only if identity, token and namespace still match.
  // 在状态之外校验替换内容，身份、写入代次和名称空间仍有效时才提交。
  async replaceFile(id: string, file: File) {
    this.checkScenario();
    const actor = this.state.actorId,
      original = this.editAsset(id, actor),
      token = this.editToken(id);
    if (original.status !== "ready" || this.replacementJobs.has(id))
      throw new Error("附件正在处理，请先完成或取消。");
    if (
      fileKind(file.name) !== original.kind ||
      file.size > 20 * 1048576 ||
      this.storageBytes() - original.size + file.size > 100 * 1048576
    )
      throw new Error("替换须保持附件类型，单文件 20 MiB，总计 100 MiB。");
    validEntryName(file.name);
    const controller = new AbortController();
    this.replacementJobs.set(id, controller);
    let preview: string | undefined;
    try {
      await new Promise<void>((resolve, reject) => {
        const timer = setTimeout(done, 850);
        function done() {
          controller.signal.removeEventListener("abort", abort);
          resolve();
        }
        function abort() {
          clearTimeout(timer);
          reject(new Error("覆盖已取消，原文件保留。"));
        }
        controller.signal.addEventListener("abort", abort, { once: true });
      });
      preview = await this.rasterPreview(
        file,
        original.kind,
        () =>
          !controller.signal.aborted &&
          !this.disposed &&
          this.editToken(id) === token,
      );
      const current = this.editAsset(id, actor);
      if (
        controller.signal.aborted ||
        this.disposed ||
        actor !== this.state.actorId ||
        this.editToken(id) !== token
      )
        throw new Error("附件或权限已变化，原文件保留。");
      this.checkScenario();
      if (this.storageBytes() - current.size + file.size > 100 * 1048576)
        throw new Error("文件容量已变化，原文件保留。");
      const next = {
        ...current,
        name: file.name,
        size: file.size,
        mime: file.type || "application/octet-stream",
        preview,
        text: undefined,
      };
      assertNamespace({
        ...this.state,
        assets: this.state.assets.map((a) => (a.id === id ? next : a)),
      });
      this.releasePreview(id);
      this.localFiles.set(id, file);
      this.uploadGenerations.set(id, token + 1);
      this.patchAsset(id, next);
      preview = undefined;
    } finally {
      if (preview?.startsWith("blob:")) URL.revokeObjectURL(preview);
      this.replacementJobs.delete(id);
    }
  }
  cancelReplacement(id: string) {
    this.editAsset(id, this.state.actorId);
    this.replacementJobs.get(id)?.abort();
  }
  private async rasterPreview(file: File, kind: AssetKind, valid = () => true) {
    if (kind !== "image") return undefined;
    const b = new Uint8Array(await file.slice(0, 12).arrayBuffer());
    const png = b[0] === 137 && b[1] === 80 && b[2] === 78 && b[3] === 71;
    const jpg = b[0] === 255 && b[1] === 216 && b[2] === 255;
    const gif = /^GIF8[79]a$/.test(String.fromCharCode(...b.slice(0, 6)));
    const webp =
      String.fromCharCode(...b.slice(0, 4)) === "RIFF" &&
      String.fromCharCode(...b.slice(8, 12)) === "WEBP";
    if (!png && !jpg && !gif && !webp) throw new Error("图片类型无法确认。");
    if (!valid()) return undefined;
    return URL.createObjectURL(
      new Blob([file], {
        type: png
          ? "image/png"
          : jpg
            ? "image/jpeg"
            : gif
              ? "image/gif"
              : "image/webp",
      }),
    );
  }
  private upload(id: string) {
    const generation = (this.uploadGenerations.get(id) ?? 0) + 1;
    this.uploadGenerations.set(id, generation);
    this.schedule(`upload-${id}`, 400, () => {
      const asset = this.state.assets.find((a) => a.id === id);
      if (!asset || asset.status !== "uploading") return;
      this.patchAsset(id, { progress: 45 });
      this.schedule(`upload-${id}`, 450, () => {
        void this.finishUpload(id, generation);
      });
    });
  }
  private async finishUpload(id: string, generation: number) {
    const file = this.localFiles.get(id),
      current = this.state.assets.find((a) => a.id === id);
    if (!file || current?.status !== "uploading") return;
    let preview: string | undefined;
    try {
      this.actor(current.owner);
      this.checkScenario();
      preview = await this.rasterPreview(
        file,
        current.kind,
        () =>
          !this.disposed &&
          this.editToken(id) === generation &&
          this.localFiles.get(id) === file &&
          this.state.assets.find((a) => a.id === id)?.status === "uploading",
      );
      if (
        this.disposed ||
        this.state.assets.find((a) => a.id === id)?.status !== "uploading" ||
        this.editToken(id) !== generation ||
        this.localFiles.get(id) !== file
      )
        return;
      this.actor(current.owner);
      this.checkScenario();
      this.patchAsset(id, { status: "ready", progress: 100, preview });
      preview = undefined;
    } catch {
      if (
        this.state.assets.find((a) => a.id === id)?.status === "uploading" &&
        this.editToken(id) === generation
      )
        this.patchAsset(id, { status: "failed" });
    } finally {
      if (preview) URL.revokeObjectURL(preview);
    }
  }
  cancelUpload(id: string) {
    const asset = this.editAsset(id, this.state.actorId);
    if (asset.status !== "uploading") throw new Error("文件不在添加中。");
    this.clearTimer(`upload-${id}`);
    this.patchAsset(id, { status: "cancelled", progress: 0 });
  }
  retryUpload(id: string) {
    const asset = this.editAsset(id, this.state.actorId);
    if (
      !["failed", "cancelled"].includes(asset.status) ||
      !this.localFiles.has(id)
    )
      throw new Error("无法重试这个文件。");
    this.patchAsset(id, { status: "uploading", progress: 0 });
    this.upload(id);
  }
  private releaseAsset(id: string) {
    for (const [url, assetId] of this.mediaPreviews)
      if (assetId === id) this.releaseMediaPreview(url);
    this.clearTimer(`upload-${id}`);
    this.releasePreview(id);
    this.localFiles.delete(id);
    this.replacementJobs.get(id)?.abort();
    this.uploadGenerations.delete(id);
  }
  private releasePreview(id: string) {
    for (const [url, assetId] of this.mediaPreviews)
      if (assetId === id) this.releaseMediaPreview(url);
    const preview = this.state.assets.find((a) => a.id === id)?.preview;
    if (preview?.startsWith("blob:")) URL.revokeObjectURL(preview);
  }
  // Media URLs are per-view leases and released on unmount, deletion or provider disposal; active content never receives an embed URL.
  // 媒体 URL 按视图租用，在卸载、删除或 Provider 销毁时释放；活动内容不会获得嵌入 URL。
  async mediaPreview(id: string) {
    const actor = this.state.actorId,
      file = this.localFiles.get(id);
    this.asset(id, actor);
    if (!file) throw new Error("合成附件没有可播放正文，请上传媒体文件。");
    const b = new Uint8Array(await file.slice(0, 16).arrayBuffer()),
      letters = (from: number, to: number) =>
        String.fromCharCode(...b.slice(from, to));
    let mime = "";
    if (letters(4, 8) === "ftyp") mime = "video/mp4";
    else if (b[0] === 0x1a && b[1] === 0x45 && b[2] === 0xdf && b[3] === 0xa3)
      mime = "video/webm";
    else if (letters(0, 3) === "ID3" || (b[0] === 255 && (b[1] & 224) === 224))
      mime = "audio/mpeg";
    else if (letters(0, 4) === "RIFF" && letters(8, 12) === "WAVE")
      mime = "audio/wav";
    else if (letters(0, 4) === "OggS") mime = "audio/ogg";
    if (!mime)
      throw new Error("只预览可确认的 MP4、WebM、MP3、WAV、Ogg 媒体。");
    if (
      actor !== this.state.actorId ||
      this.localFiles.get(id) !== file ||
      !this.canReadReference({ kind: "file", id }, actor)
    )
      throw new Error("媒体权限已变化。");
    const url = URL.createObjectURL(new Blob([file], { type: mime }));
    this.mediaPreviews.set(url, id);
    return { url, mime };
  }
  releaseMediaPreview(url: string) {
    if (this.mediaPreviews.delete(url)) URL.revokeObjectURL(url);
  }
  saveAgent(input: Agent, name: string) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.manage(actor);
      if (!name.trim() || !input.duty.trim() || !input.prompt.trim())
        throw new Error("请填写名称、职责和提示词。");
      if (
        !["演示连接 A / 通用模型", "演示连接 B / 推理模型"].includes(
          input.model,
        ) ||
        input.tools.some(
          (t) => !["read", "draft", "edit", "proposal", "execute"].includes(t),
        ) ||
        input.skills.some((id) => !this.canUseSkill(id, actor)) ||
        !["unavailable", "demo"].includes(input.sandbox)
      )
        throw new Error("只能选择演示模型和已支持的工具。");
      const old = this.state.members.find((m) => m.id === input.id);
      if (old) this.manage(actor, old);
      if (
        input.documents.some(
          (id) =>
            !this.state.documents.some(
              (a) => a.id === id && this.canReadDocument(a, actor),
            ),
        ) ||
        input.files.some(
          (id) =>
            !this.state.assets.some(
              (a) =>
                a.id === id &&
                a.status === "ready" &&
                this.canReadAsset(a, actor),
            ),
        )
      )
        throw new Error("资源授权范围无效。");
      const member: Member = old
        ? { ...old, name: name.trim() }
        : {
            id: input.id,
            name: name.trim(),
            email: "",
            kind: "agent",
            role: "member",
            status: "active",
            departments: [],
            primary: "",
          };
      const number =
        this.state.agents.find((a) => a.id === input.id)?.workspaceNumber ??
        Math.max(
          -1,
          ...this.state.folders
            .filter((f) => f.kind === "agent")
            .map((f) => Number(f.name.slice(6))),
        ) + 1;
      this.update({
        ...this.state,
        folders: this.state.folders.some(
          (f) => f.kind === "agent" && f.agent === input.id,
        )
          ? this.state.folders
          : [
              ...this.state.folders,
              {
                id: "agent-" + number,
                name: "agent-" + number,
                parent: "sandbox",
                kind: "agent",
                agent: input.id,
              },
            ],
        agents: [
          ...this.state.agents.filter((a) => a.id !== input.id),
          {
            ...structuredClone(input),
            retainWorkspace: input.retainWorkspace ?? false,
            workspaceNumber: number,
          },
        ],
        members: [
          ...this.state.members.filter((m) => m.id !== input.id),
          member,
        ],
      });
    });
  }
  saveConversation(input: Omit<Conversation, "messages">) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      const old = this.state.conversations.find((c) => c.id === input.id);
      if (old && !this.canManageGroup(old, actor))
        throw new Error("只有群主或组织管理员可修改群资料。");
      if (
        (input.announcement?.length ?? 0) > 2000 ||
        (input.avatar?.length ?? 0) > 16
      )
        throw new Error("群公告或头像过长。");
      const owner = old?.owner ?? old?.members[0] ?? actor;
      if (!input.members.includes(owner)) throw new Error("不能移除群主。");
      if (!input.name.trim() || !input.members.includes(actor))
        throw new Error("会话须有名称并包含当前用户。");
      input.members.forEach((id) => this.actor(id));
      if (input.document) this.requireDocument(input.document, actor);
      input.files.forEach((id) => this.asset(id, actor));
      if (this.actor(actor).kind !== "human")
        throw new Error("Agent 不能创建群或担任群主。");
      this.update({
        ...this.state,
        conversations: [
          ...this.state.conversations.filter((c) => c.id !== input.id),
          {
            ...structuredClone(input),
            name: input.name.trim(),
            owner,
            avatar: input.avatar ?? old?.avatar ?? "💬",
            announcement: input.announcement ?? old?.announcement ?? "",
            readBy: old?.readBy ?? {},
            messages: old?.messages ?? [],
          },
        ],
      });
    });
  }
  protected conversation(id: string, actor: string) {
    this.actor(actor);
    const c = this.state.conversations.find(
      (c) => c.id === id && c.members.includes(actor),
    );
    if (!c) throw new Error("不属于这个会话。");
    return c;
  }
  // Resolve links locally and pin readable resource versions; external cards never fetch remote pages.
  // 本地识别链接并固定可读资源版本；外链卡片不抓取远端网页。
  messageLinks(body: string, origin: string) {
    const references: ResourceReference[] = [],
      links: { url: string; internal: boolean }[] = [];
    const urls = [
      ...new Set(
        body.match(
          /https?:\/\/[^\s<>"，。]+|\/(?:docs|workspace\/documents|workspace\/files)[^\s<>"，。]*/g,
        ) ?? [],
      ),
    ].slice(0, 10);
    for (const raw of urls) {
      let url: URL;
      try {
        url = new URL(raw.replace(/[),;.!?]+$/, ""), origin);
      } catch {
        continue;
      }
      if (
        !["http:", "https:"].includes(url.protocol) ||
        url.username ||
        url.password
      )
        continue;
      const internal = url.origin === new URL(origin).origin;
      let ref: ResourceReference | undefined;
      if (internal) {
        const parts = url.pathname.split("/");
        let slug = "";
        try {
          slug = decodeURIComponent(parts[2] ?? "");
        } catch {
          links.push({ url: url.href, internal: true });
          continue;
        }
        const doc =
          parts[1] === "docs"
            ? this.state.documents.find((d) => d.slug === slug)
            : parts[1] === "workspace" && parts[2] === "documents"
              ? this.state.documents.find((d) => d.id === parts[3])
              : undefined;
        if (doc)
          ref = {
            kind: "document",
            id: doc.id,
            version:
              Number(url.searchParams.get("version")) ||
              (parts[1] === "docs" ? doc.published_revision : doc.revision),
          };
        const asset =
          url.pathname === "/workspace/files"
            ? this.state.assets.find(
                (a) => a.id === url.searchParams.get("file"),
              )
            : undefined;
        if (asset)
          ref = {
            kind: "file",
            id: asset.id,
          };
      }
      if (ref && this.canReadReference(ref)) {
        if (
          !references.some(
            (r) =>
              r.kind === ref!.kind &&
              r.id === ref!.id &&
              (r.kind === "file" ||
                (ref!.kind === "document" && r.version === ref!.version)),
          )
        )
          references.push(ref);
      } else links.push({ url: url.href, internal });
    }
    return { references, links };
  }
  // Group uploads belong to a stable group directory and keep existing upload validation and cancellation.
  // 群上传归属稳定群目录，复用既有上传校验和取消机制。
  addGroupFiles(id: string, files: File[]) {
    this.conversation(id, this.state.actorId);
    if (!files.length) return [];
    const old = this.state,
      parent = "group-media",
      folder = "group-media-" + id;
    const folders = [...old.folders];
    if (!folders.some((f) => f.id === parent))
      folders.push({ id: parent, name: "群聊媒体", parent: "attachment" });
    if (!folders.some((f) => f.id === folder))
      folders.push({ id: folder, name: id, parent, conversation: id });
    assertNamespace({ ...old, folders });
    this.update({ ...old, folders });
    try {
      this.addFiles(files, folder);
      return this.state.assets
        .filter((a) => !old.assets.some((previous) => previous.id === a.id))
        .map((a) => ({ kind: "file" as const, id: a.id }));
    } catch (error) {
      this.update(old);
      throw error;
    }
  }
  sendMessage(
    id: string,
    body: string,
    mentions: string[],
    references: ResourceReference[] = [],
    replyTo?: string,
    origin = "http://localhost:3000",
  ) {
    const actor = this.state.actorId;
    this.checkScenario();
    const c = this.conversation(id, actor);
    const detected = this.messageLinks(body, origin);
    references = [...references, ...detected.references].filter(
      (r, i, values) =>
        values.findIndex(
          (v) =>
            v.kind === r.kind &&
            v.id === r.id &&
            (v.kind === "file" ||
              (r.kind === "document" && v.version === r.version)),
        ) === i,
    );
    if ((!body.trim() && !references.length) || body.length > 8000)
      throw new Error("请填写不超过 8000 字的消息。");
    if (
      references.length > 10 ||
      references.some((r) => !this.canReadReference(r, actor))
    )
      throw new Error("引用资源不可访问或版本无效。");
    if (replyTo && !c.messages.some((m) => m.id === replyTo))
      throw new Error("回复消息不存在。");
    const selected = [...new Set(mentions)];
    selected.forEach((m) => {
      if (!c.members.includes(m)) throw new Error("只能提及会话成员。");
      this.actor(m);
    });
    const replies = selected.filter((m) =>
      this.state.agents.some((a) => a.id === m),
    );
    if (this.runners.length + this.active.size + replies.length > 20)
      throw new Error("演示回复队列已满，请等待或停止生成。");
    const messages = [
      {
        id: crypto.randomUUID(),
        author: actor,
        body: body.trim(),
        status: "ready" as const,
        mentions: selected,
        references: structuredClone(references),
        links: detected.links,
        replyTo,
        createdAt: new Date().toISOString(),
      },
      ...replies.map((agent) => ({
        id: crypto.randomUUID(),
        author: agent,
        body: "等待模拟回复…",
        status: "replying" as const,
        mentions: [],
      })),
    ];
    this.update({
      ...this.state,
      conversations: this.state.conversations.map((item) =>
        item.id === id
          ? { ...item, messages: [...item.messages, ...messages] }
          : item,
      ),
    });
    messages.slice(1).forEach((message) =>
      this.enqueue(`reply-${message.id}`, () =>
        this.schedule(`reply-${message.id}`, 1400, () => {
          try {
            this.conversation(id, actor);
            this.conversation(id, message.author);
            const agent = this.actor(message.author);
            this.checkScenario();
            const profile = this.state.agents.find((a) => a.id === agent.id)!;
            this.patchMessage(id, message.id, {
              body: `我会从「${profile.duty}」的角度处理这个问题。建议先明确文档目标，再通过任务提交可审核的修改。\n\n（合成演示回复，未调用模型）\n\n${this.memoryCitations(agent.id).some((c) => c.kind === "knowledge") ? "本次读取了获授权知识；引用卡片按成员权限展示。" : "本次未找到适用的领域知识，不编造知识来源。"}`,
              status: "ready",
              citations: this.memoryCitations(agent.id),
            });
          } catch {
            this.patchMessage(id, message.id, {
              body: "回复失败：成员已停用、权限变化或演示请求失败。",
              status: "failed",
            });
          } finally {
            this.finish(`reply-${message.id}`);
          }
        }),
      ),
    );
  }
  private patchMessage(
    id: string,
    message: string,
    patch: Partial<Conversation["messages"][number]>,
  ) {
    this.update({
      ...this.state,
      conversations: this.state.conversations.map((c) =>
        c.id === id
          ? {
              ...c,
              messages: c.messages.map((m) =>
                m.id === message ? { ...m, ...patch } : m,
              ),
            }
          : c,
      ),
    });
  }
  stopReply(id: string, message: string) {
    this.conversation(id, this.state.actorId);
    this.clearTimer(`reply-${message}`);
    this.runners = this.runners.filter((r) => r.key !== `reply-${message}`);
    this.patchMessage(id, message, {
      status: "cancelled",
      body: "模拟回复已停止。",
    });
    this.finish(`reply-${message}`);
  }
  retryReply(id: string, message: string) {
    const c = this.conversation(id, this.state.actorId),
      m = c.messages.find((m) => m.id === message);
    if (!m || !["failed", "cancelled"].includes(m.status))
      throw new Error("回复不能重试。");
    this.sendMessage(id, "请重新回答上一个问题。", [m.author]);
  }
  saveSite(input: SiteSettings) {
    const actor = this.state.actorId;
    return this.write(() => {
      if (this.actor(actor).role !== "owner")
        throw new Error("只有组织所有者可修改站点设置。");
      if (
        !input.title.trim() ||
        input.title.length > 120 ||
        input.description.length > 2000 ||
        !/^#[\da-f]{6}$/i.test(input.color)
      )
        throw new Error("请检查标题、介绍和六位十六进制品牌色。");
      for (const id of [input.logo, input.shareImage]) {
        if (!id) continue;
        const file = this.asset(id, actor);
        const version = file.status === "ready" ? file : undefined;
        if (
          version?.kind !== "image" ||
          file.visibility !== "public" ||
          !version.preview
        )
          throw new Error("品牌图片必须是已公开、可预览的图片。");
      }
      this.update({
        ...this.state,
        site: { ...input, title: input.title.trim() },
      });
    });
  }
  protected schedule(key: string, ms: number, action: () => void) {
    this.clearTimer(key);
    this.timers.set(
      key,
      setTimeout(() => {
        this.timers.delete(key);
        action();
      }, ms),
    );
  }
  protected clearTimer(key: string) {
    const timer = this.timers.get(key);
    if (timer) clearTimeout(timer);
    this.timers.delete(key);
  }
  protected enqueue(key: string, run: () => void) {
    this.runners.push({ key, run });
    this.drain();
  }
  protected assertQueueAvailable(count = 1) {
    if (this.active.size + this.runners.length + count > 20)
      throw new Error("演示执行队列已满。");
  }
  protected removeRunner(key: string) {
    this.clearTimer(key);
    this.runners = this.runners.filter((r) => r.key !== key);
    this.finish(key);
  }
  private drain() {
    while (this.active.size < 2 && this.runners.length) {
      const next = this.runners.shift()!;
      this.active.add(next.key);
      next.run();
    }
  }
  protected finish(key: string) {
    this.active.delete(key);
    this.drain();
  }
  // dispose releases local files and cancels scheduled work when the browser-owned provider is destroyed.
  // dispose 在浏览器拥有的 Provider 销毁时释放本地文件并取消计划执行。
  dispose() {
    this.disposed = true;
    this.replacementJobs.forEach((job) => job.abort());
    this.timers.forEach(clearTimeout);
    this.timers.clear();
    this.runners = [];
    this.active.clear();
    this.state.assets.forEach((a) => this.releaseAsset(a.id));
  }
}
