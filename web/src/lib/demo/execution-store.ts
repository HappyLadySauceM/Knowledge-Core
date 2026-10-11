import type { Document, Schedule, Task, TaskInput, TaskRun } from "./types";
import { KnowledgeStore } from "./knowledge-store";
import { assetReferences, assetVersion, pinAssets } from "./assets";
import { latestRun, nextOccurrence } from "./task-policy";

// ExecutionStore keeps tasks, individual attempts and schedules separate. All executions are synthetic and browser-owned.
// ExecutionStore 分离任务、每次尝试和计划。所有执行均为合成演示，由浏览器持有。
export class ExecutionStore extends KnowledgeStore {
  canViewTask(task: Task) {
    const actor = this.state.members.find(
      (m) => m.id === this.state.actorId && m.status === "active",
    );
    return Boolean(
      actor && (actor.id === task.actor || actor.role !== "member"),
    );
  }
  canViewRunResult(task: Task, run: TaskRun) {
    if (!this.canViewTask(task)) return false;
    const document = this.state.documents.find(
      (d) => d.id === (task.document || run.result),
    );
    return (
      ((!task.document && !run.result) ||
        Boolean(document && this.canReadDocument(document))) &&
      run.workspace.files.every((f) =>
        this.state.assets.some((a) => a.id === f.id && this.canReadAsset(a)),
      )
    );
  }
  private validateTask(input: TaskInput, actor: string) {
    this.actor(actor);
    const member = this.actor(input.agent);
    const profile = this.state.agents.find((a) => a.id === input.agent);
    if (
      !input.title.trim() ||
      !input.instruction.trim() ||
      input.title.length > 200 ||
      input.instruction.length > 8000
    )
      throw new Error("请填写有效的任务标题和说明。");
    if (member.kind !== "agent" || !profile)
      throw new Error("请选择有效 Agent。");
    if (
      input.conversation &&
      !this.conversation(input.conversation, actor).members.includes(
        input.agent,
      )
    )
      throw new Error("负责 Agent 必须是会话成员。");
    if (input.sourceMessage) {
      const c = input.conversation
          ? this.conversation(input.conversation, actor)
          : undefined,
        m = c?.messages.find((m) => m.id === input.sourceMessage);
      if (
        !m ||
        m.references?.some(
          (r) =>
            !this.canReadReference(r, actor) ||
            !this.canReadReference(r, input.agent),
        )
      )
        throw new Error("任务来源消息或引用权限不可用。");
    }
    const tool = input.document
      ? input.mode === "proposal"
        ? "proposal"
        : "edit"
      : "draft";
    if (
      !profile.tools.includes(tool) ||
      ((input.document || input.files.length) &&
        !profile.tools.includes("read"))
    )
      throw new Error("Agent 没有对应创作工具权限。");
    if (input.skill && !profile.skills.includes(input.skill))
      throw new Error("Agent 未启用这个 Skill；Skill 不能扩大授权。");
    if (input.skill && !this.canUseSkill(input.skill, input.agent))
      throw new Error("Skill 已停用或知识来源权限不可用。");
    const document = input.document
      ? this.requireDocument(input.document, actor)
      : undefined;
    if (document && !this.canReadDocument(document, input.agent))
      throw new Error("Agent 的文档授权不可用或已撤销。");
    input.files.forEach((id) => {
      const asset = this.asset(id, actor);
      this.asset(id, input.agent);
      if (!assetVersion(asset)) throw new Error("附件版本尚未就绪。");
    });
    return document;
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
      id: crypto.randomUUID(),
      title: input.title.trim(),
      instruction: input.instruction.trim(),
      agent: input.agent,
      actor: this.state.actorId,
      document: input.document,
      conversation: input.conversation,
      files: [...input.files],
      mode: input.mode ?? "edit",
      skill: input.skill ?? "",
      requiresCommand: input.requiresCommand ?? false,
      source,
      scheduleId,
      retention: input.retention ?? "inherit",
      sourceMessage: input.sourceMessage,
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
    const document = this.validateTask(task, task.actor);
    const id = crypto.randomUUID();
    const profile = this.state.agents.find((a) => a.id === task.agent)!;
    const skill = this.state.skills.find((s) => s.id === task.skill);
    return {
      id,
      skillSnapshot: skill
        ? {
            id: skill.id,
            version: skill.version,
            instruction: skill.instruction,
            knowledge: structuredClone(skill.versions.at(-1)!.knowledge),
          }
        : undefined,
      directory: {
        id: `directory-${id}`,
        path: `/sandbox/agent-${profile.workspaceNumber}/run-${id}/`,
        retain:
          task.retention === "retain" ||
          (task.retention !== "cleanup" && Boolean(profile.retainWorkspace)),
        status: "active",
      },
      taskId: task.id,
      attempt: this.state.runs.filter((r) => r.taskId === task.id).length + 1,
      base: document?.revision ?? 0,
      status: "queued",
      logs: ["已创建演示执行，固定基础版本与附件版本。"],
      startedAt: new Date().toISOString(),
      workspace: {
        document: document ? structuredClone(document) : undefined,
        files: task.files.map((id) => {
          const a = this.asset(id, task.actor);
          return { id, revision: a.revision, name: a.name };
        }),
      },
    };
  }
  private patchRun(id: string, patch: Partial<TaskRun>) {
    this.update({
      ...this.state,
      runs: this.state.runs.map((r) => (r.id === id ? { ...r, ...patch } : r)),
    });
  }
  private execute(task: Task, run: TaskRun) {
    const profile = this.state.agents.find((a) => a.id === task.agent)!;
    if (run.directory)
      this.update({
        ...this.state,
        folders: [
          ...this.state.folders,
          {
            id: run.directory.id,
            name: `run-${run.id}`,
            parent: `agent-${profile.workspaceNumber}`,
            kind: "run",
            agent: task.agent,
            run: run.id,
          },
        ],
      });
    this.enqueue(`run-${run.id}`, () => {
      this.patchRun(run.id, {
        status: "running",
        logs: [...run.logs, "检查实时成员、工具与资源授权。"],
      });
      this.schedule(`run-${run.id}`, 1800, () => {
        const current = this.state.runs.find((r) => r.id === run.id);
        if (!current || current.status !== "running") {
          this.finish(`run-${run.id}`);
          return;
        }
        let failure: "failed" | "blocked" = "blocked";
        try {
          this.validateTask(task, task.actor);
          if (
            run.skillSnapshot &&
            !this.canUseSkill(
              run.skillSnapshot.id,
              task.agent,
              run.skillSnapshot.version,
            )
          )
            throw new Error("执行所用 Skill 已停用或来源权限已撤销。");
          const profile = this.state.agents.find((a) => a.id === task.agent)!;
          if (
            task.requiresCommand &&
            (profile.sandbox !== "demo" || !profile.tools.includes("execute"))
          )
            throw new Error("命令沙箱未配置或命令工具未授权；未执行任何命令。");
          run.workspace.files.forEach((f) => {
            const asset = this.asset(f.id, task.actor);
            this.asset(f.id, task.agent);
            if (!assetVersion(asset, f.revision))
              throw new Error("基础附件版本不可用。");
          });
          failure = "failed";
          this.checkScenario();
          const basis = run.workspace.document;
          const body = pinAssets(
            `${basis?.body ?? "## 写作目标\n\n" + task.instruction}\n\n## 协作补充\n\n${task.instruction}\n\n> 由组织 Agent 生成的合成演示内容，尚未发布。`,
            this.state.assets,
          );
          assetReferences(body).forEach((r) => {
            this.asset(r.id, task.actor);
            this.asset(r.id, task.agent);
          });
          const output: TaskRun["output"] = {
            title: basis?.title ?? task.title,
            body,
            attachments: task.requiresCommand
              ? [
                  {
                    name: "整理结果.txt",
                    mime: "text/plain",
                    text: `合成沙箱产出\n${task.instruction}\n未执行实际 Shell 命令。`,
                  },
                ]
              : [],
          };
          const original = task.document
            ? this.requireDocument(task.document, task.actor)
            : undefined;
          if (
            original &&
            task.mode === "edit" &&
            original.revision !== run.base
          ) {
            this.patchRun(run.id, {
              status: "conflicted",
              output,
              endedAt: new Date().toISOString(),
              logs: [
                ...current.logs,
                `基础版本 v${run.base} 已过期，当前为 v${original.revision}。`,
                "生成结果已保留，未覆盖草稿；可以重新执行或转为提案。",
              ],
            });
            return;
          }
          const result = original?.id ?? crypto.randomUUID();
          const saved: Document = original
            ? {
                ...original,
                title: output.title,
                body,
                revision: original.revision + 1,
                version: original.version + 1,
                edited_by: task.agent,
                edit_source: "agent",
                source_run: run.id,
              }
            : {
                id: result,
                organization_id:
                  this.state.documents[0]?.organization_id ?? "demo-org",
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
                edited_by: task.agent,
                edit_source: "agent",
                source_run: run.id,
              };
          const proposing = Boolean(original && task.mode === "proposal"),
            proposalId = proposing ? crypto.randomUUID() : undefined;
          this.update({
            ...this.state,
            documents: proposing
              ? this.state.documents
              : original
                ? this.state.documents.map((d) => (d.id === result ? saved : d))
                : [saved, ...this.state.documents],
            revisions: proposing
              ? this.state.revisions
              : {
                  ...this.state.revisions,
                  [result]: [
                    structuredClone(saved),
                    ...(this.state.revisions[result] ?? []),
                  ],
                },
            proposals: proposing
              ? {
                  ...this.state.proposals,
                  [result]: [
                    {
                      id: proposalId!,
                      document_id: result,
                      author_id: task.agent,
                      title: output.title,
                      body,
                      base_revision: run.base,
                      status: "pending",
                    },
                    ...(this.state.proposals[result] ?? []),
                  ],
                }
              : {
                  ...this.state.proposals,
                  [result]: this.state.proposals[result] ?? [],
                },
            agents: original
              ? this.state.agents
              : this.state.agents.map((a) =>
                  a.id === task.agent
                    ? { ...a, documents: [...a.documents, result] }
                    : a,
                ),
            runs: this.state.runs.map((r) =>
              r.id === run.id
                ? {
                    ...r,
                    status: "succeeded",
                    result,
                    proposal: proposalId,
                    output,
                    endedAt: new Date().toISOString(),
                    logs: [
                      ...r.logs,
                      task.requiresCommand
                        ? "完成合成沙箱演示，未执行命令。"
                        : "完成合成生成，未调用模型。",
                      proposing
                        ? "已提交修改提案，等待人工审核。"
                        : "已保存文档草稿新版本；发布快照保持不变。",
                    ],
                  }
                : r,
            ),
          });
        } catch (error) {
          this.patchRun(run.id, {
            status: failure,
            endedAt: new Date().toISOString(),
            logs: [
              ...current.logs,
              error instanceof Error ? error.message : "执行失败。",
            ],
          });
        } finally {
          this.settleDirectory(run.id);
          this.finish(`run-${run.id}`);
        }
      });
    });
  }
  cancelTask(id: string, takeover = false) {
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
          ? "已交由人类接管，说明与工作结果保留。"
          : "任务已取消，不再产生结果。",
      ],
    });
    this.removeRunner(`run-${run.id}`);
    this.settleDirectory(run.id);
  }
  // Clean only disposable working directories; result snapshots and immutable source versions survive independently.
  // 仅清理可丢弃的工作目录；结果快照和不可变源版本独立保留。
  private settleDirectory(id: string) {
    const run = this.state.runs.find((r) => r.id === id);
    if (
      !run?.directory ||
      run.directory.status === "cleaned" ||
      ["queued", "running"].includes(run.status)
    )
      return;
    if (
      run.directory.retain ||
      !["succeeded", "cancelled"].includes(run.status)
    ) {
      this.patchRun(id, {
        directory: {
          ...run.directory,
          status: run.directory.retain ? "retained" : "exception",
        },
      });
      return;
    }
    this.removeDirectory(id);
  }
  private removeDirectory(id: string) {
    const run = this.state.runs.find((r) => r.id === id)!;
    this.update({
      ...this.state,
      folders: this.state.folders.filter((f) => f.id !== run.directory?.id),
      runs: this.state.runs.map((r) =>
        r.id === id && r.directory
          ? {
              ...r,
              directory: {
                ...r.directory,
                status: "cleaned" as const,
                cleanedAt: new Date().toISOString(),
              },
            }
          : r,
      ),
    });
  }
  cleanRunDirectory(id: string) {
    this.checkScenario();
    const run = this.state.runs.find((r) => r.id === id),
      task = run && this.state.tasks.find((t) => t.id === run.taskId);
    if (!run?.directory || !task || !this.canViewRunResult(task, run))
      throw new Error("无权清理执行目录。");
    if (["queued", "running"].includes(run.status))
      throw new Error("运行中的目录不能清理。");
    if (run.directory.status === "cleaned") throw new Error("目录已清理。");
    this.removeDirectory(id);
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
    const run = this.state.runs.find((r) => r.id === id),
      task = run && this.state.tasks.find((t) => t.id === run.taskId);
    this.checkScenario();
    if (
      !run ||
      !task ||
      !run.output ||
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
      runs: this.state.runs.map((r) =>
        r.id === id
          ? {
              ...r,
              proposal: proposal.id,
              result: task.document,
              logs: [...r.logs, "冲突结果已转为修改提案，待人工处理。"],
            }
          : r,
      ),
    });
  }
  importRunAttachment(runId: string, index: number) {
    const run = this.state.runs.find((r) => r.id === runId),
      task = run && this.state.tasks.find((t) => t.id === run.taskId),
      output = run?.output?.attachments[index];
    if (
      !run ||
      !task ||
      !output ||
      output.imported ||
      !this.canViewRunResult(task, run)
    )
      throw new Error("附件结果不可导入。");
    this.checkScenario();
    this.addFiles(
      [new File([output.text], output.name, { type: output.mime })],
      "",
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
      ...structuredClone(input),
      mode: input.mode ?? "edit",
      skill: input.skill ?? "",
      requiresCommand: input.requiresCommand ?? false,
      id: crypto.randomUUID(),
      actor: schedule.actor,
      title: input.title.trim(),
      instruction: input.instruction.trim(),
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
