import type {
  Agent,
  Article,
  Asset,
  AssetKind,
  Conversation,
  DemoState,
  Department,
  Invitation,
  Member,
  SiteSettings,
  Task,
} from "./types";

export const assetKinds: Record<AssetKind, string> = {
  image: "图片",
  document: "文档",
  archive: "压缩包",
  other: "其他",
};
export const taskStates = {
  queued: "排队中",
  running: "执行中",
  succeeded: "执行成功",
  failed: "执行失败",
  cancelled: "已取消",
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
  private uploadGenerations = new Map<string, number>();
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
  private checkScenario(scenario = this.state.scenario) {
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
  canReadArticle(article: Article, actorId = this.state.actorId): boolean {
    const actor = this.state.members.find(
      (m) => m.id === actorId && m.status === "active",
    );
    if (!actor) return false;
    if (actor.kind === "agent")
      return (
        this.state.agents
          .find((a) => a.id === actorId)
          ?.articles.includes(article.id) ?? false
      );
    return (
      actor.role !== "member" ||
      article.owner_id === actor.id ||
      article.visibility === "organization"
    );
  }
  protected requireArticle(id: string, actorId: string, publish = false) {
    const article = this.state.articles.find((a) => a.id === id);
    const actor = this.actor(actorId);
    if (
      !article ||
      !this.canReadArticle(article, actorId) ||
      actor.kind !== "human" ||
      (publish && actor.role === "member" && article.owner_id !== actorId)
    )
      throw new Error("当前身份无权操作此文章。");
    return article;
  }
  protected assertPublicAssets(body: string) {
    for (const id of assetIDs(body)) {
      const asset = this.state.assets.find((a) => a.id === id);
      if (!asset || asset.status !== "ready" || asset.visibility !== "public")
        throw new Error("文章引用了私有或不可用素材，请先明确公开素材。");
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
    for (const article of this.state.articles) {
      if (contains(article.body)) refs.push(`草稿：${article.title}`);
      if (
        this.state.published[article.id] &&
        contains(this.state.published[article.id].body)
      )
        refs.push(`发布版本：${article.title}`);
      if (this.state.revisions[article.id]?.some((r) => contains(r.body)))
        refs.push(`历史版本：${article.title}`);
      if (this.state.proposals[article.id]?.some((p) => contains(p.body)))
        refs.push(`修改提案：${article.title}`);
    }
    if (this.state.site.logo === id) refs.push("站点 Logo");
    if (this.state.site.shareImage === id) refs.push("站点分享图片");
    if (this.state.conversations.some((c) => c.files.includes(id)))
      refs.push("协作会话素材");
    if (this.state.tasks.some((t) => t.files.includes(id)))
      refs.push("任务素材");
    return refs;
  }
  private asset(id: string, actor: string) {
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
      if (!input.name.trim()) throw new Error("文件夹名称不能为空。");
      let parent = input.parent;
      const seen = new Set([input.id]);
      while (parent) {
        if (seen.has(parent)) throw new Error("不能移入自身或子文件夹。");
        seen.add(parent);
        const p = this.state.folders.find((f) => f.id === parent);
        if (!p) throw new Error("文件夹不存在。");
        parent = p.parent;
      }
      this.update({
        ...this.state,
        folders: this.state.folders.some((f) => f.id === input.id)
          ? this.state.folders.map((f) =>
              f.id === input.id ? { ...input, name: input.name.trim() } : f,
            )
          : [...this.state.folders, { ...input, name: input.name.trim() }],
      });
    });
  }
  deleteFolder(id: string) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      if (
        this.state.folders.some((f) => f.parent === id) ||
        this.state.assets.some((a) => a.folder === id)
      )
        throw new Error("文件夹非空，请先移动内容。");
      this.update({
        ...this.state,
        folders: this.state.folders.filter((f) => f.id !== id),
      });
    });
  }
  updateAssets(
    ids: string[],
    changes: Partial<Pick<Asset, "name" | "folder" | "visibility">>,
  ) {
    const actor = this.state.actorId;
    return this.write(() => {
      ids.forEach((id) => this.editAsset(id, actor));
      if (changes.name !== undefined && !changes.name.trim())
        throw new Error("文件名称不能为空。");
      if (
        changes.folder &&
        !this.state.folders.some((f) => f.id === changes.folder)
      )
        throw new Error("文件夹不存在。");
      if (
        changes.visibility === "private" &&
        ids.some((id) =>
          this.references(id).some((r) => /发布版本|站点/.test(r)),
        )
      )
        throw new Error("公开文章或站点正在引用，不能改为私有。");
      this.update({
        ...this.state,
        assets: this.state.assets.map((a) =>
          ids.includes(a.id) ? { ...a, ...changes } : a,
        ),
      });
    });
  }
  deleteAssets(ids: string[]) {
    const actor = this.state.actorId;
    return this.write(() => {
      ids.forEach((id) => {
        this.editAsset(id, actor);
        if (this.references(id).length)
          throw new Error("文件仍被引用，不能删除。");
      });
      for (const id of ids) this.releaseAsset(id);
      this.update({
        ...this.state,
        assets: this.state.assets.filter((a) => !ids.includes(a.id)),
        agents: this.state.agents.map((a) => ({
          ...a,
          files: a.files.filter((id) => !ids.includes(id)),
        })),
      });
    });
  }
  // Reserve the entire batch before starting previews. Only recognized raster signatures receive object URLs.
  // 开始预览前预留整批容量；仅识别出栅格图片签名的文件获得对象 URL。
  addFiles(files: File[], folder: string) {
    this.actor();
    this.checkScenario(
      this.state.scenario === "failure" ? "normal" : this.state.scenario,
    );
    if (folder && !this.state.folders.some((f) => f.id === folder))
      throw new Error("文件夹不存在。");
    if (!files.length) return;
    if (
      files.length > 30 ||
      files.some((f) => f.size > 20 * 1048576) ||
      this.state.assets.reduce((sum, f) => sum + f.size, 0) +
        files.reduce((sum, f) => sum + f.size, 0) >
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
      folder,
      owner: this.state.actorId,
      visibility: "private",
      status: "uploading",
      progress: 0,
    }));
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
    try {
      this.actor(current.owner);
      this.checkScenario();
      let preview: string | undefined;
      if (current.kind === "image") {
        const b = new Uint8Array(await file.slice(0, 12).arrayBuffer());
        const png = b[0] === 137 && b[1] === 80 && b[2] === 78 && b[3] === 71;
        const jpg = b[0] === 255 && b[1] === 216 && b[2] === 255;
        const gif = String.fromCharCode(...b.slice(0, 6)).match(/^GIF8[79]a$/);
        const webp =
          String.fromCharCode(...b.slice(0, 4)) === "RIFF" &&
          String.fromCharCode(...b.slice(8, 12)) === "WEBP";
        if (!png && !jpg && !gif && !webp)
          throw new Error("图片类型无法确认。");
        if (
          this.state.assets.find((a) => a.id === id)?.status !== "uploading" ||
          this.uploadGenerations.get(id) !== generation ||
          this.localFiles.get(id) !== file
        )
          return;
        this.actor(current.owner);
        this.checkScenario();
        preview = URL.createObjectURL(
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
      if (
        this.state.assets.find((a) => a.id === id)?.status !== "uploading" ||
        this.uploadGenerations.get(id) !== generation ||
        this.localFiles.get(id) !== file
      ) {
        if (preview) URL.revokeObjectURL(preview);
        return;
      }
      this.patchAsset(id, { status: "ready", progress: 100, preview });
    } catch {
      if (
        this.state.assets.find((a) => a.id === id)?.status === "uploading" &&
        this.uploadGenerations.get(id) === generation &&
        this.localFiles.get(id) === file
      )
        this.patchAsset(id, { status: "failed" });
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
    this.clearTimer(`upload-${id}`);
    const asset = this.state.assets.find((a) => a.id === id);
    if (asset?.preview?.startsWith("blob:")) URL.revokeObjectURL(asset.preview);
    this.localFiles.delete(id);
    this.uploadGenerations.delete(id);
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
        input.tools.some((t) => !["read", "draft", "proposal"].includes(t))
      )
        throw new Error("只能选择演示模型和已支持的工具。");
      const old = this.state.members.find((m) => m.id === input.id);
      if (old) this.manage(actor, old);
      if (
        input.articles.some(
          (id) =>
            !this.state.articles.some(
              (a) => a.id === id && this.canReadArticle(a, actor),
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
      this.update({
        ...this.state,
        agents: [
          ...this.state.agents.filter((a) => a.id !== input.id),
          structuredClone(input),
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
      if (!input.name.trim() || !input.members.includes(actor))
        throw new Error("会话须有名称并包含当前用户。");
      input.members.forEach((id) => this.actor(id));
      if (input.article) this.requireArticle(input.article, actor);
      input.files.forEach((id) => this.asset(id, actor));
      const old = this.state.conversations.find((c) => c.id === input.id);
      if (old && !old.members.includes(actor))
        throw new Error("无权修改这个会话。");
      this.update({
        ...this.state,
        conversations: [
          ...this.state.conversations.filter((c) => c.id !== input.id),
          {
            ...structuredClone(input),
            name: input.name.trim(),
            messages: old?.messages ?? [],
          },
        ],
      });
    });
  }
  private conversation(id: string, actor: string) {
    this.actor(actor);
    const c = this.state.conversations.find(
      (c) => c.id === id && c.members.includes(actor),
    );
    if (!c) throw new Error("不属于这个会话。");
    return c;
  }
  sendMessage(id: string, body: string, mentions: string[]) {
    const actor = this.state.actorId;
    this.checkScenario();
    const c = this.conversation(id, actor);
    if (!body.trim() || body.length > 8000)
      throw new Error("请填写不超过 8000 字的消息。");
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
            const agent = this.actor(message.author);
            this.checkScenario();
            const profile = this.state.agents.find((a) => a.id === agent.id)!;
            this.patchMessage(id, message.id, {
              body: `我会从「${profile.duty}」的角度处理这个问题。建议先明确文章目标，再通过任务提交可审核的修改。\n\n（合成演示回复，未调用模型）`,
              status: "ready",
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
  createTask(
    input: Pick<
      Task,
      "title" | "instruction" | "agent" | "conversation" | "article" | "files"
    >,
  ): string {
    this.checkScenario();
    const actor = this.state.actorId;
    this.actor(actor);
    if (!input.title.trim() || !input.instruction.trim())
      throw new Error("请填写任务标题和说明。");
    if (
      input.conversation &&
      !this.conversation(input.conversation, actor).members.includes(
        input.agent,
      )
    )
      throw new Error("负责 Agent 必须是会话成员。");
    const profile = this.state.agents.find((a) => a.id === input.agent);
    this.actor(input.agent);
    if (
      !profile ||
      !profile.tools.includes(input.article ? "proposal" : "draft") ||
      ((input.article || input.files.length) && !profile.tools.includes("read"))
    )
      throw new Error("Agent 没有对应创作工具权限。");
    const article = input.article
      ? this.requireArticle(input.article, actor)
      : undefined;
    if (article && !this.canReadArticle(article, input.agent))
      throw new Error("Agent 无权访问目标文章。");
    input.files.forEach((id) => {
      this.asset(id, actor);
      this.asset(id, input.agent);
    });
    if (this.runners.length + this.active.size >= 20)
      throw new Error("演示执行队列已满。");
    const task: Task = {
      title: input.title.trim(),
      instruction: input.instruction.trim(),
      agent: input.agent,
      conversation: input.conversation,
      article: input.article,
      files: [...input.files],
      id: crypto.randomUUID(),
      actor,
      base: article?.revision ?? 0,
      status: "queued",
      logs: ["任务已分派，等待执行。"],
    };
    this.update({ ...this.state, tasks: [task, ...this.state.tasks] });
    this.runTask(task.id);
    return task.id;
  }
  private patchTask(id: string, patch: Partial<Task>) {
    this.update({
      ...this.state,
      tasks: this.state.tasks.map((t) =>
        t.id === id ? { ...t, ...patch } : t,
      ),
    });
  }
  private runTask(id: string) {
    this.enqueue(`task-${id}`, () => {
      this.patchTask(id, {
        status: "running",
        logs: ["已认领演示任务。", "检查成员、文章与素材授权。"],
      });
      this.schedule(`task-${id}`, 1800, () => {
        const task = this.state.tasks.find((t) => t.id === id);
        if (!task || task.status !== "running") {
          this.finish(`task-${id}`);
          return;
        }
        try {
          this.checkScenario();
          this.actor(task.actor);
          this.actor(task.agent);
          const profile = this.state.agents.find((a) => a.id === task.agent);
          if (
            !profile?.tools.includes(task.article ? "proposal" : "draft") ||
            ((task.article || task.files.length) &&
              !profile.tools.includes("read"))
          )
            throw new Error("Agent 创作权限已撤销。");
          task.files.forEach((id) => {
            this.asset(id, task.actor);
            this.asset(id, task.agent);
          });
          const original = task.article
            ? this.requireArticle(task.article, task.actor)
            : undefined;
          if (original && !this.canReadArticle(original, task.agent))
            throw new Error("Agent 的文章授权已撤销。");
          const basis = original
            ? this.state.revisions[original.id]?.find(
                (r) => r.revision === task.base,
              )
            : undefined;
          if (original && !basis) throw new Error("任务基础版本不可用。");
          const body = `${basis?.body ?? "## 写作目标\n\n" + task.instruction}\n\n## 协作补充\n\n${task.instruction}\n\n> 由组织 Agent 生成的合成演示内容，等待人工审核。`;
          assetIDs(body).forEach((id) => {
            this.asset(id, task.actor);
            this.asset(id, task.agent);
          });
          const result = original?.id ?? crypto.randomUUID();
          const article: Article | undefined = original
            ? undefined
            : {
                id: result,
                organization_id:
                  this.state.articles[0]?.organization_id ?? "demo-org",
                owner_id: task.agent,
                title: task.title,
                slug: `agent-draft-${result}`,
                body,
                category: "协作写作",
                tags: ["Agent"],
                visibility: "organization",
                revision: 1,
                published_revision: 0,
                version: 1,
              };
          this.update({
            ...this.state,
            articles: article
              ? [article, ...this.state.articles]
              : this.state.articles,
            revisions: article
              ? {
                  ...this.state.revisions,
                  [result]: [structuredClone(article)],
                }
              : this.state.revisions,
            proposals: {
              ...this.state.proposals,
              [result]: original
                ? [
                    {
                      id: crypto.randomUUID(),
                      article_id: result,
                      author_id: task.agent,
                      title: basis!.title,
                      body,
                      base_revision: task.base,
                      status: "pending",
                    },
                    ...(this.state.proposals[result] ?? []),
                  ]
                : [],
            },
            tasks: this.state.tasks.map((t) =>
              t.id === id
                ? {
                    ...t,
                    status: "succeeded",
                    result,
                    logs: [
                      ...t.logs,
                      "完成模拟生成。",
                      original
                        ? "已提交修改提案，等待人工审核。"
                        : "已创建草稿，尚未发布。",
                    ],
                  }
                : t,
            ),
          });
        } catch (error) {
          this.patchTask(id, {
            status: "failed",
            logs: [
              ...task.logs,
              error instanceof Error ? error.message : "执行失败。",
            ],
          });
        } finally {
          this.finish(`task-${id}`);
        }
      });
    });
  }
  cancelTask(id: string, takeover = false) {
    const task = this.state.tasks.find((t) => t.id === id);
    if (!task || !["queued", "running", "failed"].includes(task.status))
      throw new Error("任务已结束。");
    const actor = this.actor();
    if (actor.id !== task.actor && actor.role === "member")
      throw new Error("无权处理这个任务。");
    this.clearTimer(`task-${id}`);
    this.runners = this.runners.filter((r) => r.key !== `task-${id}`);
    this.patchTask(id, {
      status: "cancelled",
      takenOver: takeover,
      logs: [
        ...task.logs,
        takeover
          ? "已由人类接管，请手动继续编辑。"
          : "任务已取消，不再产生结果。",
      ],
    });
    this.finish(`task-${id}`);
  }
  retryTask(id: string) {
    const task = this.state.tasks.find((t) => t.id === id);
    if (!task || !["failed", "cancelled"].includes(task.status))
      throw new Error("任务不能重试。");
    const actor = this.actor();
    if (actor.id !== task.actor && actor.role === "member")
      throw new Error("无权重试这个任务。");
    return this.createTask(task);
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
      for (const id of [input.logo, input.shareImage].filter(Boolean)) {
        const file = this.asset(id, actor);
        if (
          file.kind !== "image" ||
          file.visibility !== "public" ||
          file.status !== "ready" ||
          !file.preview
        )
          throw new Error("品牌图片必须是已公开、可预览的图片。");
      }
      this.update({
        ...this.state,
        site: { ...input, title: input.title.trim() },
      });
    });
  }
  private schedule(key: string, ms: number, action: () => void) {
    this.clearTimer(key);
    this.timers.set(
      key,
      setTimeout(() => {
        this.timers.delete(key);
        action();
      }, ms),
    );
  }
  private clearTimer(key: string) {
    const timer = this.timers.get(key);
    if (timer) clearTimeout(timer);
    this.timers.delete(key);
  }
  private enqueue(key: string, run: () => void) {
    this.runners.push({ key, run });
    this.drain();
  }
  private drain() {
    while (this.active.size < 2 && this.runners.length) {
      const next = this.runners.shift()!;
      this.active.add(next.key);
      next.run();
    }
  }
  private finish(key: string) {
    this.active.delete(key);
    this.drain();
  }
  // dispose releases local files and cancels scheduled work when the browser-owned provider is destroyed.
  // dispose 在浏览器拥有的 Provider 销毁时释放本地文件并取消计划执行。
  dispose() {
    this.timers.forEach(clearTimeout);
    this.timers.clear();
    this.runners = [];
    this.active.clear();
    this.state.assets.forEach((a) => this.releaseAsset(a.id));
  }
}
