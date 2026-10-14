import type {
  Document,
  Schedule,
  Task,
  TaskInput,
  TaskRun,
  ExecutionContext,
  ResourceReference,
} from "./types";
import { KnowledgeStore } from "./knowledge-store";
import { assetReferences, validateAssets, validEntryName } from "./assets";
import { latestRun, nextOccurrence } from "./task-policy";

// The platform records each attempt; all prototype execution remains browser-owned and synthetic.
// 平台分别记录每次尝试；所有原型执行仍由浏览器持有，使用合成结果。
export class ExecutionStore extends KnowledgeStore {
  canViewTask(task: Task) {
    const actor = this.state.members.find(
      (m) => m.id === this.state.actorId && m.status === "active",
    );
    if (
      task.conversation &&
      !this.state.conversations.some(
        (c) =>
          c.id === task.conversation && c.members.includes(this.state.actorId),
      )
    )
      return false;
    return Boolean(
      actor?.kind === "human" &&
      (actor.id === task.actor || actor.role !== "member"),
    );
  }
  canViewRunResult(task: Task, run: TaskRun) {
    if (!this.canViewTask(task)) return false;
    if (
      run.workspace.document?.memorySources &&
      !this.canReadSources(run.workspace.document.memorySources)
    )
      return false;
    if (
      task.conversation &&
      !this.state.conversations.some(
        (c) =>
          c.id === task.conversation && c.members.includes(this.state.actorId),
      )
    )
      return false;
    const doc = this.state.documents.find(
      (d) => d.id === (task.document || run.result),
    );
    if (
      task.kind === "document" &&
      (task.document || run.result) &&
      (!doc || !this.canReadDocument(doc))
    )
      return false;
    if (run.workspace.asset) {
      const asset = this.state.assets.find(
        (a) => a.id === run.workspace.asset!.id,
      );
      if (
        asset
          ? !this.canReadAsset(asset)
          : !(run.status === "succeeded" && task.assetAction === "delete")
      )
        return false;
      if (
        !asset &&
        run.workspace.asset.sourceConversation &&
        !this.state.conversations.some(
          (c) =>
            c.id === run.workspace.asset!.sourceConversation &&
            c.members.includes(this.state.actorId),
        )
      )
        return false;
    }
    return (
      (run.workspace.sources ?? []).every((r) => this.canReadReference(r)) &&
      run.workspace.files.every((f) =>
        this.state.assets.some((a) => a.id === f.id && this.canReadAsset(a)),
      )
    );
  }
  private normalize(
    input: TaskInput,
  ): Omit<Task, "id" | "actor" | "source" | "scheduleId"> {
    return {
      ...structuredClone(input),
      title: input.title.trim(),
      instruction: input.instruction.trim(),
      kind: input.kind ?? "document",
      documentAction: input.documentAction ?? "edit",
      mode: input.mode ?? "edit",
      asset: input.asset ?? "",
      assetAction: input.assetAction ?? "generate",
      newName: input.newName ?? "",
      replacement: input.replacement ?? "",
      allowPublicReplacement: input.allowPublicReplacement ?? false,
      skill: input.skill ?? "",
    };
  }
  private context(task: TaskInput, actor: string) {
    return this.executionContext(actor, task.agent, task.conversation);
  }
  private validateTask(input: TaskInput, actor: string) {
    const task = this.normalize(input),
      context = this.context(task, actor);
    if (
      !task.title ||
      !task.instruction ||
      task.title.length > 200 ||
      task.instruction.length > 8000
    )
      throw new Error("请填写有效的任务标题和说明。");
    if (
      !["document", "attachment"].includes(task.kind) ||
      !["edit", "proposal", "publish"].includes(task.mode)
    )
      throw new Error("任务类型或结果方式无效。");
    if (task.skill && !this.canUseSkillForExecution(task.skill, context))
      throw new Error("Agent 未启用这个 Skill，或知识来源权限不可用。");
    if (task.sourceMessage) {
      const group = this.conversation(task.conversation, actor),
        message = group.messages.find((m) => m.id === task.sourceMessage);
      if (
        !message ||
        message.references?.some((r) => !this.canReadInContext(r, context))
      )
        throw new Error("任务来源消息或引用权限不可用。");
    }
    for (const id of task.files) {
      if (!this.canReadInContext({ kind: "file", id }, context))
        throw new Error("参考附件不可访问或尚未就绪。");
    }
    if (task.kind === "document") {
      if (
        !["edit", "metadata"].includes(task.documentAction) ||
        (task.documentAction === "metadata" && !task.document) ||
        (task.mode === "proposal" && !task.document)
      )
        throw new Error("此操作需要选择已有文档。");
      if (
        (task.category && task.category.length > 80) ||
        (task.tags &&
          (task.tags.length > 20 || task.tags.some((t) => t.length > 40)))
      )
        throw new Error("请检查分类和标签长度。");
      const doc = task.document
        ? this.requireDocument(task.document, actor, task.mode === "publish")
        : undefined;
      if (
        doc &&
        !this.canReadInContext(
          { kind: "document", id: doc.id, version: doc.revision },
          context,
        )
      )
        throw new Error("文档来源权限不可用。");
      return doc;
    }
    if (task.mode !== "edit") throw new Error("附件任务没有文档发布方式。");
    if (
      ![
        "generate",
        "rename",
        "replace",
        "public",
        "private",
        "delete",
      ].includes(task.assetAction)
    )
      throw new Error("附件操作无效。");
    if (task.assetAction === "generate") {
      const name = validEntryName(task.newName || "整理结果.md");
      if (!/\.(txt|md)$/i.test(name))
        throw new Error("合成生成仅支持 .txt / .md 附件。");
    } else {
      if (!this.canReadInContext({ kind: "file", id: task.asset }, context))
        throw new Error("目标附件不可访问或尚未就绪。");
      const asset = this.editAsset(task.asset, actor);
      if (task.assetAction === "rename") validEntryName(task.newName);
      if (task.assetAction === "replace") {
        if (
          !task.replacement ||
          task.replacement === task.asset ||
          !this.canReadInContext(
            { kind: "file", id: task.replacement },
            context,
          )
        )
          throw new Error("请选择可访问的替换素材。");
        if (asset.visibility === "public" && !task.allowPublicReplacement)
          throw new Error("替换公开附件须明确允许更新公开素材。");
        if (this.asset(task.replacement, actor).kind !== asset.kind)
          throw new Error("替换须保持附件类型。");
      }
    }
    return undefined;
  }
  createTask(
    input: TaskInput,
    source: Task["source"] = "manual",
    scheduleId?: string,
  ): string {
    this.checkScenario();
    this.validateTask(input, this.state.actorId);
    this.assertQueueAvailable();
    const task: Task = {
      ...this.normalize(input),
      id: crypto.randomUUID(),
      actor: this.state.actorId,
      source,
      scheduleId,
    };
    const run = this.newRun(task);
    this.update({
      ...this.state,
      tasks: [task, ...this.state.tasks],
      runs: [run, ...this.state.runs],
    });
    this.execute(task, run);
    return task.id;
  }
  private newRun(task: Task): TaskRun {
    const document = this.validateTask(task, task.actor),
      context = this.context(task, task.actor),
      skill = this.state.skills.find((s) => s.id === task.skill);
    const words = task.instruction
      .split(/[\s，。、；,;]+/)
      .filter((w) => w.length > 1);
    const documents = this.state.documents
      .filter(
        (d) =>
          d.id !== document?.id &&
          words.some((w) =>
            `${d.title} ${d.category} ${d.tags.join(" ")}`.includes(w),
          ) &&
          this.canReadInContext(
            { kind: "document", id: d.id, version: d.revision },
            context,
          ),
      )
      .slice(0, 3)
      .map((d) => (task.mode === "publish" ? this.state.published[d.id] : d))
      .filter((d): d is Document => Boolean(d));
    const knowledgeDocuments = (skill?.versions.at(-1)?.knowledge ?? [])
      .map((k) => {
        const entry = this.state.knowledge.find((v) => v.id === k.id);
        return (
          entry && this.state.documents.find((d) => d.id === entry.documentId)
        );
      })
      .filter((d): d is Document => Boolean(d));
    const sources: ResourceReference[] = [
      ...documents,
      ...knowledgeDocuments,
    ].map((d) => ({ kind: "document", id: d.id, version: d.revision }));
    if (task.sourceMessage)
      sources.push(
        ...(this.state.conversations
          .find((c) => c.id === task.conversation)
          ?.messages.find((m) => m.id === task.sourceMessage)?.references ??
          []),
      );
    const asset =
      task.kind === "attachment" && task.assetAction !== "generate"
        ? this.asset(task.asset, task.actor)
        : undefined;
    const replacement =
      task.kind === "attachment" &&
      task.assetAction === "replace" &&
      task.replacement
        ? this.asset(task.replacement, task.actor)
        : undefined;
    return {
      id: crypto.randomUUID(),
      taskId: task.id,
      attempt: this.state.runs.filter((r) => r.taskId === task.id).length + 1,
      base: document?.revision ?? 0,
      status: "queued",
      startedAt: new Date().toISOString(),
      logs: [
        "已创建演示执行，记录发起者、目标及资料快照。",
        "自动检索使用标题、分类和标签的关键词匹配，最多三篇参考文档。",
      ],
      publication: { status: "not-requested" },
      skillSnapshot: skill
        ? {
            id: skill.id,
            version: skill.version,
            instruction: skill.instruction,
            knowledge: structuredClone(skill.versions.at(-1)!.knowledge),
          }
        : undefined,
      workspace: {
        document: document ? structuredClone(document) : undefined,
        documents: structuredClone(documents),
        sources: structuredClone(sources),
        files: task.files.map((id) => ({
          id,
          name: this.asset(id, task.actor).name,
        })),
        asset: asset ? structuredClone(asset) : undefined,
        assetToken: asset ? this.editToken(asset.id) : undefined,
        replacement: replacement ? structuredClone(replacement) : undefined,
        replacementToken: replacement
          ? this.editToken(replacement.id)
          : undefined,
      },
    };
  }
  private patchRun(id: string, patch: Partial<TaskRun>) {
    this.update({
      ...this.state,
      runs: this.state.runs.map((r) => (r.id === id ? { ...r, ...patch } : r)),
    });
  }
  private checkRun(task: Task, run: TaskRun): ExecutionContext {
    const current = this.state.runs.find((r) => r.id === run.id);
    if (this.disposed || !current || current.status !== "running")
      throw new Error("本次执行已取消或结束。");
    this.validateTask(task, task.actor);
    const context = this.context(task, task.actor);
    if (
      run.skillSnapshot &&
      !this.canUseSkillForExecution(
        run.skillSnapshot.id,
        context,
        run.skillSnapshot.version,
      )
    )
      throw new Error("执行所用 Skill 已停用或来源权限已撤销。");
    if (run.workspace.sources?.some((r) => !this.canReadInContext(r, context)))
      throw new Error("检索或知识来源权限已撤销。");
    return context;
  }
  private assertPublicationSources(task: Task, run: TaskRun) {
    if (
      task.conversation ||
      run.workspace.document?.memorySources?.length ||
      run.workspace.files.some(
        (f) => this.asset(f.id, task.actor).visibility !== "public",
      ) ||
      run.workspace.sources?.some((r) =>
        r.kind === "file"
          ? this.asset(r.id, task.actor).visibility !== "public"
          : !this.state.published[r.id] ||
            this.state.published[r.id].revision !== r.version ||
            Boolean(this.state.published[r.id].memorySources?.length),
      )
    )
      throw new Error("发布来源包含受限资料，请先处理来源与公开范围。");
  }
  private execute(task: Task, run: TaskRun) {
    this.enqueue(`run-${run.id}`, () => {
      this.patchRun(run.id, {
        status: "running",
        logs: [...run.logs, "检查发起者当前权限与明确任务范围。"],
      });
      this.schedule(`run-${run.id}`, 1800, () => {
        void this.complete(task, run);
      });
    });
  }
  private sourcesForResult(task: Task, run: TaskRun) {
    return [
      ...(run.workspace.document?.memorySources ?? []),
      ...(run.workspace.sources ?? []).flatMap((r) =>
        r.kind === "document"
          ? (this.state.revisions[r.id]?.find((d) => d.revision === r.version)
              ?.memorySources ?? [])
          : [],
      ),
      ...(task.conversation
        ? [
            {
              groupId: task.conversation,
              messageIds: task.sourceMessage ? [task.sourceMessage] : [],
              references: [
                ...(run.workspace.sources ?? []),
                ...task.files.map((id) => ({ kind: "file" as const, id })),
              ],
            },
          ]
        : []),
    ];
  }
  private async complete(task: Task, run: TaskRun) {
    let output: TaskRun["output"],
      stage:
        | Awaited<ReturnType<ExecutionStore["stageAssetReplacement"]>>
        | undefined;
    let failure: "blocked" | "failed" | "conflicted" = "blocked";
    try {
      this.checkRun(task, run);
      failure = "failed";
      this.checkScenario();
      failure = "blocked";
      const basis = run.workspace.document;
      const body =
        task.kind === "document"
          ? validateAssets(
              task.documentAction === "metadata"
                ? basis!.body
                : `${basis?.body ?? "## 写作目标"}\n\n## 协作补充\n\n${task.instruction}\n\n> 合成演示内容，未调用模型。`,
              this.state.assets,
            )
          : "";
      output = {
        title: basis?.title ?? task.title,
        body,
        attachments: [],
        changes: [],
      };
      if (task.kind === "document") {
        const context = this.context(task, task.actor);
        if (
          assetReferences(body).some(
            (r) => !this.canReadInContext({ kind: "file", id: r.id }, context),
          )
        )
          throw new Error("生成内容引用了不可访问附件。");
        const old = task.document
          ? this.requireDocument(
              task.document,
              task.actor,
              task.mode === "publish",
            )
          : undefined;
        if (
          old &&
          task.mode !== "proposal" &&
          (old.revision !== run.base || old.version !== basis!.version)
        ) {
          failure = "conflicted";
          throw new Error(
            `基础版本 v${run.base} 已过期，当前为 v${old.revision}。结果已保留，未覆盖草稿。`,
          );
        }
        const category =
            task.documentAction === "metadata"
              ? (task.category ?? basis!.category).trim()
              : (basis?.category ?? "协作写作"),
          tags =
            task.documentAction === "metadata"
              ? [
                  ...new Set(
                    (task.tags ?? basis!.tags)
                      .map((t) => t.trim())
                      .filter(Boolean),
                  ),
                ]
              : (basis?.tags ?? ["Agent"]);
        output.changes = [
          task.documentAction === "metadata"
            ? `分类：${category || "无"}；标签：${tags.join("、") || "无"}`
            : "生成正文修改",
          task.mode === "publish"
            ? "保存并发布本轮版本"
            : task.mode === "proposal"
              ? "已提交修改提案"
              : "已保存文档草稿新版本；公开版本不变。",
        ];
        if (task.mode === "publish") {
          this.assertPublicAssets(body);
          this.assertPublicationSources(task, run);
        }
        this.checkRun(task, run);
        const id = old?.id ?? crypto.randomUUID(),
          proposal = task.mode === "proposal";
        const saved: Document = old
          ? {
              ...old,
              body,
              category,
              tags,
              revision: old.revision + 1,
              version: old.version + 1,
              edited_by: task.agent,
              edit_source: "agent",
              source_run: run.id,
            }
          : {
              id,
              organization_id:
                this.state.documents[0]?.organization_id ?? "demo-org",
              owner_id: task.actor,
              title: task.title,
              slug: `agent-draft-${id}`,
              body,
              category,
              tags,
              visibility: "organization",
              revision: 1,
              published_revision: 0,
              version: 1,
              edited_by: task.agent,
              edit_source: "agent",
              source_run: run.id,
            };
        const sourceGroups = this.sourcesForResult(task, run);
        if (sourceGroups.length)
          saved.memorySources = structuredClone(sourceGroups);
        if (task.mode === "publish") {
          saved.published_revision = saved.revision;
          saved.version += 1;
        }
        const proposalId = proposal ? crypto.randomUUID() : undefined;
        const current = this.state.runs.find((r) => r.id === run.id)!;
        this.update({
          ...this.state,
          documents: proposal
            ? this.state.documents
            : old
              ? this.state.documents.map((d) => (d.id === id ? saved : d))
              : [saved, ...this.state.documents],
          published:
            task.mode === "publish"
              ? { ...this.state.published, [id]: structuredClone(saved) }
              : this.state.published,
          revisions: proposal
            ? this.state.revisions
            : {
                ...this.state.revisions,
                [id]: [
                  structuredClone(saved),
                  ...(this.state.revisions[id] ?? []),
                ],
              },
          proposals: proposal
            ? {
                ...this.state.proposals,
                [id]: [
                  {
                    id: proposalId!,
                    document_id: id,
                    author_id: task.agent,
                    title: saved.title,
                    body,
                    category,
                    tags,
                    memorySources: saved.memorySources,
                    base_revision: run.base,
                    status: "pending",
                  },
                  ...(this.state.proposals[id] ?? []),
                ],
              }
            : this.state.proposals,
          runs: this.state.runs.map((r) =>
            r.id === run.id
              ? {
                  ...r,
                  status: "succeeded",
                  output,
                  result: id,
                  proposal: proposalId,
                  publication:
                    task.mode === "publish"
                      ? { status: "published", revision: saved.revision }
                      : { status: "not-requested" },
                  endedAt: new Date().toISOString(),
                  logs: [
                    ...current.logs,
                    "完成合成生成，未调用模型。",
                    ...output!.changes!,
                  ],
                }
              : r,
          ),
        });
      } else {
        const asset = run.workspace.asset;
        if (task.assetAction === "generate") {
          output.attachments = [
            {
              name: validEntryName(task.newName || "整理结果.md"),
              mime: "text/markdown",
              text: `# ${task.title}\n\n${task.instruction}\n\n合成演示结果，未调用模型。`,
            },
          ];
          output.changes = ["已生成附件，等待明确导入"];
        } else {
          if (this.editToken(task.asset) !== run.workspace.assetToken) {
            failure = "conflicted";
            throw new Error("附件写入代次已变化，原附件保留。");
          }
          if (task.assetAction === "replace") {
            if (
              this.editToken(task.replacement) !==
              run.workspace.replacementToken
            ) {
              failure = "conflicted";
              throw new Error("替换素材已变化。");
            }
            stage = await this.stageAssetReplacement(
              asset!,
              run.workspace.replacement!,
              task.actor,
            );
            this.checkRun(task, run);
            failure = "failed";
            this.checkScenario();
            failure = "conflicted";
            stage.commit();
            output.changes = [`已替换 ${asset!.name} 的正文，稳定附件 ID 不变`];
          } else if (task.assetAction === "delete") {
            this.assertAssetDeletion([task.asset], task.actor, task.id);
            this.removeAssets([task.asset]);
            output.changes = [`已删除 ${asset!.name}`];
          } else {
            const changes =
              task.assetAction === "rename"
                ? { name: validEntryName(task.newName) }
                : { visibility: task.assetAction as "public" | "private" };
            this.assertAssetChanges([task.asset], changes, task.actor);
            this.commitAssetMetadata(task.asset, changes);
            output.changes = [
              task.assetAction === "rename"
                ? `改名为 ${task.newName}`
                : task.assetAction === "public"
                  ? "已明确公开附件"
                  : "已设为私有附件",
            ];
          }
        }
        const current = this.state.runs.find((r) => r.id === run.id)!;
        this.patchRun(run.id, {
          status: "succeeded",
          output,
          result: task.asset || undefined,
          endedAt: new Date().toISOString(),
          logs: [
            ...current.logs,
            "完成合成演示，未调用模型。",
            ...output.changes!,
          ],
        });
      }
    } catch (error) {
      const current = this.state.runs.find((r) => r.id === run.id);
      if (!this.disposed && current?.status === "running")
        this.patchRun(run.id, {
          status: failure,
          output,
          publication:
            task.mode === "publish"
              ? {
                  status: "blocked",
                  reason: error instanceof Error ? error.message : "发布失败",
                }
              : { status: "not-requested" },
          endedAt: new Date().toISOString(),
          logs: [
            ...current.logs,
            error instanceof Error ? error.message : "执行失败。",
          ],
        });
    } finally {
      stage?.dispose();
      this.finish(`run-${run.id}`);
    }
  }
  cancelTask(id: string, takeover = false) {
    this.checkScenario();
    const task = this.state.tasks.find((t) => t.id === id),
      run = task && latestRun(this.state, task);
    if (!task || !this.canViewTask(task)) throw new Error("无权处理这个任务。");
    if (
      !run ||
      !["queued", "running", "failed", "blocked", "conflicted"].includes(
        run.status,
      )
    )
      throw new Error("任务已结束。");
    this.patchRun(run.id, {
      status: "cancelled",
      takenOver: takeover,
      endedAt: new Date().toISOString(),
      logs: [
        ...run.logs,
        takeover
          ? "已交由人类接管，说明与结果保留。"
          : "任务已取消，后续结果不再提交。",
      ],
    });
    this.removeRunner(`run-${run.id}`);
  }
  retryTask(id: string) {
    const task = this.state.tasks.find((t) => t.id === id),
      previous = task && latestRun(this.state, task);
    if (!task || !this.canViewTask(task)) throw new Error("无权重试这个任务。");
    if (
      !previous ||
      !["failed", "blocked", "conflicted", "cancelled"].includes(
        previous.status,
      )
    )
      throw new Error("任务不能重试。");
    this.checkScenario();
    this.assertQueueAvailable();
    const run = this.newRun(task);
    this.update({ ...this.state, runs: [run, ...this.state.runs] });
    this.execute(task, run);
    return id;
  }
  convertRunToProposal(id: string) {
    this.checkScenario();
    const run = this.state.runs.find((r) => r.id === id),
      task = run && this.state.tasks.find((t) => t.id === run.taskId);
    if (
      !run?.output ||
      !task ||
      task.kind !== "document" ||
      run.status !== "conflicted" ||
      run.proposal ||
      !this.canViewRunResult(task, run)
    )
      throw new Error("结果不能转为提案。");
    this.validateTask({ ...task, mode: "proposal" }, task.actor);
    const proposal = {
      id: crypto.randomUUID(),
      document_id: task.document,
      author_id: task.agent,
      title: run.output.title,
      body: run.output.body,
      category: task.documentAction === "metadata" ? task.category : undefined,
      tags: task.documentAction === "metadata" ? task.tags : undefined,
      memorySources: this.sourcesForResult(task, run),
      base_revision: run.base,
      status: "pending" as const,
    };
    this.update({
      ...this.state,
      proposals: {
        ...this.state.proposals,
        [task.document]: [
          proposal,
          ...(this.state.proposals[task.document] ?? []),
        ],
      },
    });
    this.patchRun(id, {
      proposal: proposal.id,
      result: task.document,
      logs: [...run.logs, "冲突结果已转为修改提案，待人工处理。"],
    });
  }
  importRunAttachment(runId: string, index: number) {
    this.checkScenario();
    const run = this.state.runs.find((r) => r.id === runId),
      task = run && this.state.tasks.find((t) => t.id === run.taskId),
      output = run?.output?.attachments[index];
    if (
      !run ||
      !task ||
      run.status !== "succeeded" ||
      !output ||
      output.imported ||
      !this.canViewRunResult(task, run)
    )
      throw new Error("附件结果不可导入。");
    this.validateTask(task, task.actor);
    this.addFiles(
      [new File([output.text], output.name, { type: output.mime })],
      task.conversation || undefined,
    );
    const imported = this.state.assets[0].id;
    this.patchRun(runId, {
      output: {
        ...run.output!,
        attachments: run.output!.attachments.map((a, i) =>
          i === index ? { ...a, imported } : a,
        ),
      },
    });
  }
  saveSchedule(
    input: Omit<Schedule, "actor" | "nextAt" | "timezone" | "history">,
  ) {
    const actor = this.state.actorId;
    return this.write(() => {
      const old = this.state.schedules.find((s) => s.id === input.id);
      if (old && old.actor !== actor && this.actor(actor).role === "member")
        throw new Error("无权管理这个计划。");
      if (!input.name.trim()) throw new Error("请填写计划名称。");
      this.validateTask(input.input, old?.actor ?? actor);
      const schedule: Schedule = {
        ...structuredClone(input),
        name: input.name.trim(),
        actor: old?.actor ?? actor,
        nextAt: nextOccurrence(input, new Date()),
        timezone: "Asia/Shanghai",
        history: old?.history ?? [],
      };
      this.update({
        ...this.state,
        schedules: [
          schedule,
          ...this.state.schedules.filter((s) => s.id !== input.id),
        ],
      });
    });
  }
  private ownedSchedule(id: string) {
    const schedule = this.state.schedules.find((s) => s.id === id);
    const actor = this.actor();
    if (!schedule || (actor.id !== schedule.actor && actor.role === "member"))
      throw new Error("无权管理这个计划。");
    return schedule;
  }
  setScheduleEnabled(id: string, enabled: boolean) {
    this.checkScenario();
    const schedule = this.ownedSchedule(id);
    const nextAt = enabled
      ? nextOccurrence(schedule, new Date())
      : schedule.nextAt;
    this.update({
      ...this.state,
      schedules: this.state.schedules.map((s) =>
        s.id === id ? { ...s, enabled, nextAt } : s,
      ),
    });
  }
  deleteSchedule(id: string) {
    this.checkScenario();
    this.ownedSchedule(id);
    this.update({
      ...this.state,
      schedules: this.state.schedules.filter((s) => s.id !== id),
    });
  }
  triggerSchedule(id: string): string | undefined {
    this.checkScenario();
    const schedule = this.ownedSchedule(id);
    if (!schedule.enabled) throw new Error("计划已暂停。");
    const at = new Date().toISOString();
    const live = this.state.tasks
      .filter((t) => t.scheduleId === id)
      .some((t) =>
        ["queued", "running"].includes(latestRun(this.state, t)?.status ?? ""),
      );
    if (live) {
      this.update({
        ...this.state,
        schedules: this.state.schedules.map((s) =>
          s.id === id
            ? {
                ...s,
                history: [
                  {
                    at,
                    status: "skipped",
                    reason: "同计划已有未结束执行，本次跳过。",
                  },
                  ...s.history,
                ],
              }
            : s,
        ),
      });
      return;
    }
    // Trigger under the schedule owner's identity; the caller's management role must not expand execution permissions.
    // 按计划所有者身份触发；调用方的管理角色不得扩大执行权限。
    const input = schedule.input;
    this.validateTask(input, schedule.actor);
    this.assertQueueAvailable();
    const task: Task = {
      ...this.normalize(input),
      id: crypto.randomUUID(),
      actor: schedule.actor,
      source: "schedule",
      scheduleId: id,
    };
    const run = this.newRun(task);
    const nextAt =
      schedule.kind === "once"
        ? schedule.nextAt
        : nextOccurrence(
            schedule,
            new Date(Math.max(Date.now(), new Date(schedule.nextAt).getTime())),
          );
    this.update({
      ...this.state,
      tasks: [task, ...this.state.tasks],
      runs: [run, ...this.state.runs],
      schedules: this.state.schedules.map((s) =>
        s.id === id
          ? {
              ...s,
              enabled: s.kind === "once" ? false : s.enabled,
              nextAt,
              history: [
                {
                  at,
                  status: "created",
                  reason: "显式模拟触发，创建独立任务。",
                  taskId: task.id,
                },
                ...s.history,
              ],
            }
          : s,
      ),
    });
    this.execute(task, run);
    return task.id;
  }
}
