import { WorkspaceStore } from "./workspace-store";
import { knowledgeBody } from "./knowledge-fixtures";
import type {
  Document,
  KnowledgeCandidate,
  KnowledgeDomain,
  KnowledgeSource,
  KnowledgeVersion,
  ResourceReference,
  Skill,
} from "./types";

export const policyNames = {
  review: "审核后生效",
  knowledge: "知识自动更新，Skill 审核",
  automatic: "知识与 Skill 全自动",
};
export class KnowledgeStore extends WorkspaceStore {
  saveSkill(
    input: Pick<
      Skill,
      "id" | "name" | "description" | "instruction" | "domainId" | "version"
    >,
    knowledgeIds: string[],
  ) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      const old = this.state.skills.find((s) => s.id === input.id);
      if (
        old?.builtin ||
        (old?.domainId && !this.canMaintainDomain(old.domainId, actor)) ||
        !input.domainId ||
        !this.canMaintainDomain(input.domainId, actor)
      )
        throw new Error("内置 Skill 不可编辑，或没有领域维护权限。");
      if (old && old.version !== input.version)
        throw new Error("Skill 版本已变化，编辑内容保留。");
      if (
        !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(input.id) ||
        input.id.length > 64 ||
        !input.name.trim() ||
        !input.description.trim() ||
        !input.instruction.trim() ||
        input.instruction.length > 16000
      )
        throw new Error("请填写有效 Skill 名称、描述与步骤。");
      const domain = this.state.domains.find((d) => d.id === input.domainId);
      if (!domain || domain.archived) throw new Error("领域已归档或不存在。");
      const knowledge = knowledgeIds.map((id) => {
        const k = this.state.knowledge.find((k) => k.id === id);
        if (!k || k.domainId !== domain.id || !this.canReadKnowledge(id, actor))
          throw new Error("知识引用无效或无权访问。");
        return { id, version: k.versions.at(-1)!.version };
      });
      const version = (old?.version ?? 0) + 1,
        s: Skill = {
          ...input,
          name: input.name.trim(),
          builtin: false,
          status: old?.status ?? "active",
          version,
          versions: [
            ...(old?.versions ?? []),
            { version, instruction: input.instruction, knowledge },
          ],
        };
      this.update({
        ...this.state,
        skills: [...this.state.skills.filter((s) => s.id !== input.id), s],
      });
    });
  }
  assignCandidateDomain(id: string, domainId: string) {
    this.checkScenario();
    const c = this.state.candidates.find((c) => c.id === id);
    if (
      !c ||
      c.knowledgeApplied ||
      c.status !== "pending" ||
      !this.canViewCandidate(c) ||
      !this.canMaintainDomain(domainId)
    )
      throw new Error("无权归类候选。");
    const { knowledge, skill, document } = this.domainFacts(domainId);
    this.patchCandidate(id, {
      domainId,
      base: knowledge?.versions.at(-1)?.version ?? 0,
      documentBase: document?.revision ?? 0,
      skillBase: skill?.version ?? 0,
      reason: "已人工选择领域并固定基础版本。",
    });
  }
  canMaintainDomain(id: string, actor = this.state.actorId) {
    const member = this.state.members.find(
        (m) => m.id === actor && m.status === "active",
      ),
      domain = this.state.domains.find((d) => d.id === id);
    return Boolean(
      member?.kind === "human" &&
      (member.role !== "member" || domain?.maintainers.includes(actor)),
    );
  }
  saveDomain(input: KnowledgeDomain) {
    const actor = this.state.actorId;
    return this.write(() => {
      this.actor(actor);
      const old = this.state.domains.find((d) => d.id === input.id);
      if (!this.canMaintainDomain(input.id, actor))
        throw new Error("只有领域维护者或组织管理员可管理领域。");
      if (old && old.version !== input.version)
        throw new Error("领域版本已变化。");
      const name = input.name.trim(),
        aliases = [
          ...new Set(input.aliases.map((a) => a.trim()).filter(Boolean)),
        ];
      if (
        !name ||
        name.length > 100 ||
        !input.description.trim() ||
        input.description.length > 2000 ||
        aliases.length > 20 ||
        aliases.some((a) => a.length > 100)
      )
        throw new Error("请填写有效名称、别名和说明。");
      if (!["review", "knowledge", "automatic"].includes(input.policy))
        throw new Error("更新策略无效。");
      if (
        !input.maintainers.length ||
        input.maintainers.some((id) => this.actor(id).kind !== "human")
      )
        throw new Error("维护者必须是活跃的人类成员。");
      const keys = [name, ...aliases].map((v) => v.toLowerCase());
      if (
        this.state.domains.some(
          (d) =>
            d.id !== input.id &&
            [d.name, ...d.aliases].some((v) => keys.includes(v.toLowerCase())),
        )
      )
        throw new Error("领域名称或别名与已有领域冲突。");
      this.update({
        ...this.state,
        domains: [
          ...this.state.domains.filter((d) => d.id !== input.id),
          {
            ...structuredClone(input),
            name,
            aliases,
            version: (old?.version ?? 0) + 1,
          },
        ],
      });
    });
  }
  canViewCandidate(candidate: KnowledgeCandidate) {
    return (
      this.canReadSources(candidate.sources) &&
      this.state.conversations.some(
        (c) =>
          c.id === candidate.groupId && c.members.includes(this.state.actorId),
      )
    );
  }
  private domainFacts(domainId: string) {
    const knowledge = this.state.knowledge.find((k) => k.domainId === domainId),
      skill = this.state.skills.find((s) => s.domainId === domainId),
      document =
        knowledge &&
        this.state.documents.find((d) => d.id === knowledge.documentId);
    return { knowledge, skill, document };
  }
  // The simulator uses explicit keywords and fixtures, not model confidence. Source ranges are recorded before entering the bounded shared runner queue.
  // 模拟器使用明确关键词与预置场景，不代表模型置信度。来源范围在进入有界共享执行队列前记录。
  extractGroup(
    groupId: string,
    trigger: "manual" | "quiet",
    simulation: "normal" | "conflict" | "duplicate" | "unknown" = "normal",
  ) {
    this.checkScenario();
    const actor = this.state.actorId,
      c = this.conversation(groupId, actor);
    if (this.actor(actor).kind !== "human")
      throw new Error("请由人类触发讨论沉淀。");
    const existing = this.state.extractions.find(
      (e) => e.groupId === groupId && ["queued", "running"].includes(e.status),
    );
    if (existing) return existing.id;
    const used = new Set(
      this.state.extractions
        .filter((e) => e.groupId === groupId && e.status === "succeeded")
        .flatMap((e) => e.messageIds),
    );
    const messages = c.messages.filter(
      (m) =>
        m.status === "ready" &&
        this.state.members.find((member) => member.id === m.author)?.kind ===
          "human" &&
        !used.has(m.id),
    );
    if (!messages.length)
      throw new Error("没有尚未处理的人类讨论，重复范围不会再次创建。");
    this.assertQueueAvailable();
    const id = crypto.randomUUID(),
      messageIds = messages.map((m) => m.id);
    this.update({
      ...this.state,
      extractions: [
        { id, groupId, actor, messageIds, trigger, status: "queued" },
        ...this.state.extractions,
      ],
    });
    this.enqueue("extract-" + id, () => {
      this.patchExtraction(id, { status: "running" });
      this.schedule("extract-" + id, 900, () => {
        try {
          this.checkScenario();
          this.conversation(groupId, actor);
          const text = messages.map((m) => m.body).join("\n"),
            references: ResourceReference[] = messages.flatMap(
              (m) => m.references ?? [],
            );
          const sources: KnowledgeSource[] = [
            { groupId, messageIds, references },
          ];
          if (!this.canReadSources(sources, actor))
            throw new Error("讨论或引用资源权限已撤销。");
          const matches = this.state.domains
            .filter((d) => !d.archived)
            .map((domain) => ({
              domain,
              terms: [domain.name, ...domain.aliases].filter((term) =>
                text.toLowerCase().includes(term.toLowerCase()),
              ),
            }))
            .filter((v) => v.terms.length)
            .sort((a, b) => b.terms.length - a.terms.length);
          const match =
            simulation === "unknown" ||
            !matches.length ||
            matches[1]?.terms.length === matches[0].terms.length
              ? undefined
              : matches[0];
          const domain = match?.domain,
            { knowledge, skill, document } = this.domainFacts(domain?.id ?? "");
          const readableTarget = Boolean(
            document && this.canReadDocument(document, actor),
          );
          const last =
            knowledge && this.canViewKnowledge(knowledge.id, actor)
              ? knowledge.versions.at(-1)
              : undefined;
          if (readableTarget && document)
            sources[0].references.push({
              kind: "document",
              id: document.id,
              version: document.revision,
            });
          const conclusion =
            simulation === "duplicate" && last
              ? last.conclusion
              : (
                  [
                    ...new Set(
                      text
                        .split("\n")
                        .map((line) => line.trim())
                        .filter((line) =>
                          /结论|规则|决定|需要|必须|发布|审核/.test(line),
                        ),
                    ),
                  ].join("\n") ||
                  messages.at(-1)?.body ||
                  text
                ).slice(0, 4000);
          const conflict =
            simulation === "conflict" ||
            /矛盾|相反|无需审核|直接发布|自动发布/.test(text);
          const duplicate = Boolean(
            last &&
            conclusion.replace(/\s/g, "") ===
              last.conclusion.replace(/\s/g, ""),
          );
          const change = !domain
            ? "unknown"
            : conflict
              ? "conflict"
              : duplicate
                ? "duplicate"
                : /纠正|修正|更正/.test(text)
                  ? "correction"
                  : knowledge
                    ? "supplement"
                    : "new";
          const candidate: KnowledgeCandidate = {
            id: crypto.randomUUID(),
            domainId: domain?.id ?? "",
            actor,
            groupId,
            conclusion,
            evidence: "合成提炼：依据所选人类消息，不分析媒体正文。",
            scope: domain?.description ?? "待确认适用领域",
            example: "请在应用前补充可验证示例。",
            questions: [
              ...(last?.questions ?? []),
              ...messages
                .filter((m) => /[?？]/.test(m.body))
                .map((m) => m.body.slice(0, 200)),
            ],
            sources,
            change,
            reason: !domain
              ? "未匹配到唯一领域，需要人工归类；不会自动新建。"
              : conflict
                ? "结论可能与既有流程冲突，保留候选待处理。"
                : "关键词匹配：" + match!.terms.join("、"),
            base: last?.version ?? 0,
            documentBase: readableTarget ? (document?.revision ?? 0) : 0,
            skillBase:
              skill && this.canViewSkill(skill.id, actor) ? skill.version : 0,
            status: "pending",
            format: "fragment",
          };
          this.update({
            ...this.state,
            candidates: [candidate, ...this.state.candidates],
          });
          this.patchExtraction(id, {
            status: "succeeded",
            candidate: candidate.id,
          });
          if (
            domain &&
            change !== "conflict" &&
            candidate.questions.length === 0 &&
            domain.policy !== "review"
          ) {
            try {
              this.applyCandidate(
                candidate.id,
                undefined,
                domain.policy === "automatic",
                actor,
              );
            } catch (error) {
              this.patchCandidate(candidate.id, {
                reason:
                  error instanceof Error
                    ? error.message
                    : "自动更新失败，请人工处理。",
              });
            }
          }
        } catch (error) {
          this.patchExtraction(id, {
            status: "failed",
            reason: error instanceof Error ? error.message : "提炼失败。",
          });
        } finally {
          this.finish("extract-" + id);
        }
      });
    });
    return id;
  }
  private patchExtraction(
    id: string,
    patch: Partial<import("./types").Extraction>,
  ) {
    this.update({
      ...this.state,
      extractions: this.state.extractions.map((e) =>
        e.id === id ? { ...e, ...patch } : e,
      ),
    });
  }
  private patchCandidate(id: string, patch: Partial<KnowledgeCandidate>) {
    this.update({
      ...this.state,
      candidates: this.state.candidates.map((c) =>
        c.id === id ? { ...c, ...patch } : c,
      ),
    });
  }
  private validateCandidate(c: KnowledgeCandidate, actor: string) {
    this.actor(actor);
    if (!this.canMaintainDomain(c.domainId, actor))
      throw new Error("发起身份没有目标领域维护权限，需人工处理。");
    const domain = this.state.domains.find((d) => d.id === c.domainId);
    if (!domain || domain.archived) throw new Error("领域不存在或已归档。");
    if (
      !c.conclusion.trim() ||
      !c.evidence.trim() ||
      !c.scope.trim() ||
      c.conclusion.length > 8000
    )
      throw new Error("请填写有效结论、依据与适用范围。");
    if (!this.canReadSources(c.sources, actor))
      throw new Error("来源权限不可用。");
    return domain;
  }
  // Knowledge, its Document version and the corresponding Skill update commit together after all source, permission and base-version checks.
  // 知识、对应文档版本与 Skill 更新在全部来源、权限、基础版本检查通过后一起提交。
  applyCandidate(
    id: string,
    changes?: Pick<
      KnowledgeCandidate,
      | "domainId"
      | "conclusion"
      | "evidence"
      | "scope"
      | "example"
      | "questions"
      | "format"
    >,
    withSkill = true,
    actor = this.state.actorId,
  ) {
    this.checkScenario();
    const original = this.state.candidates.find((c) => c.id === id);
    if (!original || original.status !== "pending")
      throw new Error("候选已处理或不存在。");
    const c = { ...original, ...changes };
    this.validateCandidate(c, actor);
    const reassigned = c.domainId !== original.domainId,
      { knowledge, skill, document } = this.domainFacts(c.domainId),
      last = knowledge?.versions.at(-1);
    if (reassigned) {
      c.base = last?.version ?? 0;
      c.documentBase = document?.revision ?? 0;
      c.skillBase = skill?.version ?? 0;
    }
    if (knowledge?.status === "disabled")
      throw new Error("知识已停用，请先明确恢复。");
    if (document && !this.canReadDocument(document, actor))
      throw new Error("无权更新目标知识文档。");
    if (
      (last?.version ?? 0) !== c.base ||
      (document?.revision ?? 0) !== c.documentBase
    )
      throw new Error("基础版本已变化，候选保留；请重新核对或重新提炼。");
    if (withSkill && (skill?.version ?? 0) !== c.skillBase)
      throw new Error("Skill 基础版本已变化，候选保留。");
    if (!changes && (c.change === "conflict" || c.change === "unknown"))
      throw new Error("矛盾或未知领域需要人工修改确认。");
    if (document && !changes && document.body !== knowledgeBody(last!))
      throw new Error("知识文档已有独立编辑，需要人工合并。");
    const sources = this.mergeSources(last?.sources ?? [], c.sources);
    if (
      document &&
      this.state.members
        .filter(
          (m) => m.status === "active" && this.canReadDocument(document, m.id),
        )
        .some((m) => !this.canReadSources(sources, m.id))
    )
      throw new Error("来源权限与目标知识可见范围不匹配，需处理授权。");
    const duplicate = Boolean(
      last &&
      c.change === "duplicate" &&
      (c.conclusion === last.conclusion ||
        last.fragments?.some((f) => f.text === c.conclusion)),
    );
    if (
      c.knowledgeApplied &&
      (!last ||
        ["conclusion", "evidence", "scope", "example"].some(
          (key) => c[key as "conclusion"] !== last[key as "conclusion"],
        ) ||
        JSON.stringify(c.questions) !== JSON.stringify(last.questions))
    )
      throw new Error("知识已生效；修改内容请新建纠正候选，当前只审核 Skill。");
    const keepKnowledge = duplicate || Boolean(c.knowledgeApplied);
    const v: KnowledgeVersion = {
      version: keepKnowledge ? last!.version : (last?.version ?? 0) + 1,
      conclusion: c.conclusion,
      evidence: c.evidence,
      scope: c.scope,
      example: c.example,
      questions: c.questions,
      sources,
      fragments: keepKnowledge
        ? last?.fragments
        : c.format === "fragment"
          ? [
              ...(last?.fragments ?? []),
              {
                id: c.id,
                title: "讨论片段 " + ((last?.fragments?.length ?? 0) + 1),
                text: c.conclusion,
                sources: c.sources,
              },
            ]
          : last?.fragments,
    };
    if (new TextEncoder().encode(knowledgeBody(v)).length > 1048576)
      throw new Error("知识文档超过 1 MiB，请人工整理或拆分。");
    const entry = knowledge ?? {
      id: crypto.randomUUID(),
      domainId: c.domainId,
      documentId: crypto.randomUUID(),
      title: this.state.domains.find((d) => d.id === c.domainId)!.name,
      versions: [],
      status: "active" as const,
      helpful: 0,
    };
    const nextEntry = {
      ...entry,
      versions: keepKnowledge
        ? entry.versions.map((old) =>
            old.version === v.version ? { ...old, sources } : old,
          )
        : [...entry.versions, v],
    };
    let doc: Document;
    if (document)
      doc = {
        ...document,
        body: keepKnowledge ? document.body : knowledgeBody(v),
        revision: keepKnowledge ? document.revision : document.revision + 1,
        version: keepKnowledge ? document.version : document.version + 1,
        memorySources: sources,
        edited_by: actor,
        edit_source: "knowledge",
        source_run: undefined,
      };
    else {
      const template = this.state.documents[0];
      doc = {
        ...template,
        id: entry.documentId,
        owner_id: actor,
        title: entry.title,
        slug: "knowledge-" + entry.id,
        body: knowledgeBody(v),
        category: "组织知识",
        tags: [],
        visibility: "private",
        revision: 1,
        version: 1,
        published_revision: 0,
        memorySources: sources,
        edited_by: actor,
        edit_source: "knowledge",
        source_run: undefined,
      };
    }
    const registry = [...this.state.skills];
    let skillBase = c.skillBase;
    if (withSkill && !duplicate) {
      const instruction = `适用：${v.scope}\n\n步骤：\n1. 读取获授权的知识与资源。\n2. ${v.conclusion}\n3. 检查证据、版本与资源权限。\n4. 未解决问题交由人类处理。\n\n边界：不扩大工具权限，不自动公开文档。\n示例：${v.example}`;
      const updated: Skill = skill
        ? {
            ...skill,
            version: skill.version + 1,
            instruction,
            versions: [
              ...skill.versions,
              {
                version: skill.version + 1,
                instruction,
                knowledge: [{ id: entry.id, version: v.version }],
              },
            ],
          }
        : {
            id: "skill-" + c.domainId,
            name: entry.title + "工作流程",
            description: "领域知识对应的合成工作流程。",
            domainId: c.domainId,
            builtin: false,
            status: "active",
            version: 1,
            instruction,
            versions: [
              {
                version: 1,
                instruction,
                knowledge: [{ id: entry.id, version: v.version }],
              },
            ],
          };
      const i = registry.findIndex((s) => s.id === updated.id);
      if (i < 0) registry.push(updated);
      else registry[i] = updated;
      skillBase = updated.version;
    }
    const done = withSkill || duplicate;
    this.update({
      ...this.state,
      knowledge: [
        ...this.state.knowledge.filter((k) => k.id !== entry.id),
        nextEntry,
      ],
      skills: registry,
      documents: [...this.state.documents.filter((d) => d.id !== doc.id), doc],
      revisions: {
        ...this.state.revisions,
        [doc.id]: keepKnowledge
          ? (this.state.revisions[doc.id] ?? [doc])
          : [structuredClone(doc), ...(this.state.revisions[doc.id] ?? [])],
      },
      proposals: {
        ...this.state.proposals,
        [doc.id]: this.state.proposals[doc.id] ?? [],
      },
      candidates: this.state.candidates.map((old) =>
        old.id === id
          ? {
              ...c,
              status: done ? "accepted" : "pending",
              knowledgeApplied: true,
              applied: {
                from: c.applied?.from ?? c.documentBase,
                to: doc.revision,
                knowledge: v.version,
                skill: skillBase,
              },
              base: v.version,
              documentBase: doc.revision,
              skillBase,
              reason: done
                ? duplicate
                  ? "重复内容仅补充来源，没有新增版本。"
                  : "已更新知识和 Skill；未自动授权 Agent，也未公开发布。"
                : "知识已自动更新，Skill 仍等待审核。",
            }
          : old,
      ),
    });
  }
  rebaseCandidate(id: string) {
    const c = this.state.candidates.find((c) => c.id === id);
    if (!c || !this.canViewCandidate(c)) throw new Error("无权查看候选。");
    const { knowledge, document, skill } = this.domainFacts(c.domainId);
    this.patchCandidate(id, {
      base: knowledge?.versions.at(-1)?.version ?? 0,
      documentBase: document?.revision ?? 0,
      skillBase: skill?.version ?? 0,
      reason: "已重新读取基础版本；请查看差异后明确确认。",
    });
  }
  rejectCandidate(id: string, reason: string) {
    this.checkScenario();
    const c = this.state.candidates.find((c) => c.id === id);
    if (
      !c ||
      c.status !== "pending" ||
      !this.canViewCandidate(c) ||
      (!this.canMaintainDomain(c.domainId) && c.actor !== this.state.actorId)
    )
      throw new Error("无权处理或已处理。");
    if (!reason.trim()) throw new Error("请填写驳回理由。");
    this.patchCandidate(id, {
      status: "rejected",
      reviewReason: reason.trim(),
    });
  }
  mergeCandidates(id: string, otherId: string) {
    this.checkScenario();
    const c = this.state.candidates.find((c) => c.id === id),
      other = this.state.candidates.find((c) => c.id === otherId);
    if (
      !c ||
      !other ||
      id === otherId ||
      c.status !== "pending" ||
      other.status !== "pending" ||
      c.domainId !== other.domainId ||
      c.conclusion !== other.conclusion ||
      !this.canViewCandidate(c) ||
      !this.canViewCandidate(other) ||
      !this.canMaintainDomain(c.domainId)
    )
      throw new Error("仅可合并同领域、同结论且有权限的待处理候选。");
    const sources = this.mergeSources(c.sources, other.sources);
    this.update({
      ...this.state,
      candidates: this.state.candidates.map((v) =>
        v.id === id
          ? { ...v, sources }
          : v.id === otherId
            ? { ...v, status: "merged" }
            : v,
      ),
    });
  }
  private mergeSources(first: KnowledgeSource[], second: KnowledgeSource[]) {
    const result = structuredClone(first);
    for (const source of second) {
      const same = result.find((s) => s.groupId === source.groupId);
      if (same) {
        same.messageIds = [
          ...new Set([...same.messageIds, ...source.messageIds]),
        ];
        same.references = [
          ...same.references,
          ...source.references.filter(
            (r) =>
              !same.references.some(
                (old) =>
                  old.kind === r.kind &&
                  old.id === r.id &&
                  (old.kind === "file" ||
                    (r.kind === "document" && old.version === r.version)),
              ),
          ),
        ];
      } else result.push(structuredClone(source));
    }
    return result;
  }
  feedbackKnowledge(id: string, helpful: boolean, reason = "") {
    this.checkScenario();
    const entry = this.state.knowledge.find((k) => k.id === id);
    if (!entry || !this.canReadKnowledge(id)) throw new Error("无权查看知识。");
    if (helpful) {
      this.update({
        ...this.state,
        knowledge: this.state.knowledge.map((k) =>
          k.id === id ? { ...k, helpful: k.helpful + 1 } : k,
        ),
      });
      return;
    }
    if (!reason.trim()) throw new Error("请说明需要纠正的内容。");
    const v = entry.versions.at(-1)!,
      doc = this.state.documents.find((d) => d.id === entry.documentId)!;
    this.update({
      ...this.state,
      candidates: [
        {
          id: crypto.randomUUID(),
          domainId: entry.domainId,
          actor: this.state.actorId,
          groupId: v.sources[0].groupId,
          ...v,
          conclusion: reason,
          change: "correction",
          reason: "用户反馈：需要纠正，尚未替换正式知识。",
          base: v.version,
          documentBase: doc.revision,
          skillBase:
            this.state.skills.find((s) => s.domainId === entry.domainId)
              ?.version ?? 0,
          status: "pending",
        },
        ...this.state.candidates,
      ],
    });
  }
  setKnowledgeStatus(id: string, status: "active" | "disabled") {
    this.checkScenario();
    const k = this.state.knowledge.find((k) => k.id === id);
    if (
      !k ||
      !this.canMaintainDomain(k.domainId) ||
      !this.canReadSources(k.versions.at(-1)!.sources)
    )
      throw new Error("无权维护知识。");
    this.update({
      ...this.state,
      knowledge: this.state.knowledge.map((v) =>
        v.id === id ? { ...v, status } : v,
      ),
    });
  }
  setSkillStatus(id: string, status: "active" | "disabled") {
    this.checkScenario();
    const s = this.state.skills.find((s) => s.id === id);
    if (!s || s.builtin || !this.canMaintainDomain(s.domainId ?? ""))
      throw new Error("内置 Skill 不可修改，或无维护权限。");
    this.update({
      ...this.state,
      skills: this.state.skills.map((v) =>
        v.id === id ? { ...v, status } : v,
      ),
    });
  }
  restoreKnowledge(id: string, version: number) {
    this.checkScenario();
    const k = this.state.knowledge.find((k) => k.id === id),
      v = k?.versions.find((v) => v.version === version);
    if (
      !k ||
      !v ||
      !this.canMaintainDomain(k.domainId) ||
      !this.canReadSources(v.sources)
    )
      throw new Error("无权恢复版本。");
    const doc = this.state.documents.find((d) => d.id === k.documentId)!;
    const c: KnowledgeCandidate = {
      id: crypto.randomUUID(),
      domainId: k.domainId,
      actor: this.state.actorId,
      groupId: v.sources[0].groupId,
      ...v,
      change: "correction",
      reason: "恢复历史内容并生成新版本。",
      base: k.versions.at(-1)!.version,
      documentBase: doc.revision,
      skillBase:
        this.state.skills.find((s) => s.domainId === k.domainId)?.version ?? 0,
      status: "pending",
    };
    this.update({ ...this.state, candidates: [c, ...this.state.candidates] });
    this.applyCandidate(c.id, c);
  }
  restoreSkill(id: string, version: number) {
    this.checkScenario();
    const s = this.state.skills.find((s) => s.id === id),
      v = s?.versions.find((v) => v.version === version);
    if (
      !s ||
      !v ||
      s.builtin ||
      !this.canMaintainDomain(s.domainId ?? "") ||
      !v.knowledge.every((k) =>
        this.canViewKnowledge(k.id, undefined, k.version),
      )
    )
      throw new Error("无权恢复 Skill。");
    this.update({
      ...this.state,
      skills: this.state.skills.map((old) =>
        old.id === id
          ? {
              ...s,
              version: s.version + 1,
              instruction: v.instruction,
              versions: [...s.versions, { ...v, version: s.version + 1 }],
            }
          : old,
      ),
    });
  }
}
