"use client";
import dynamic from "next/dynamic";
import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { BookOpen, Layers, Plus, Sparkles } from "lucide-react";
import { SafeLink } from "../providers";
import { useDemo } from "../prototype-context";
import { Markdown } from "../markdown";
import { Button } from "../ui/button";
import { Badge } from "../ui/badge";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Sheet, SheetContent, SheetTitle, SheetDescription } from "../ui/sheet";
import {
  Checks,
  Field,
  ListPager,
  Modal,
  ModuleEmpty,
  ModulePage,
  Selection,
  useAction,
} from "./common";
import { TaskLauncher } from "./tasks";
import { MessageResources } from "./message-resources";
import { policyNames } from "@/lib/demo/knowledge-store";
import { knowledgeBody } from "@/lib/demo/knowledge-fixtures";
import type {
  KnowledgeCandidate,
  KnowledgeDomain,
  KnowledgeSource,
  Skill,
} from "@/lib/demo/types";

const Diff = dynamic(() => import("../merge-view"), { ssr: false });
function Sources({ sources }: { sources: KnowledgeSource[] }) {
  const { store, state } = useDemo();
  return (
    <div className="space-y-3 text-xs">
      <h3 className="font-semibold">来源与依据</h3>
      {sources.map((source, i) =>
        store.canReadSources([source]) ? (
          <div key={i} className="rounded-lg border p-3 space-y-2">
            <SafeLink
              href={`/workspace/ai?group=${source.groupId}`}
              className="text-primary underline"
            >
              {state.conversations.find((c) => c.id === source.groupId)?.name} ·{" "}
              {source.messageIds.length} 条消息
            </SafeLink>
            {source.messageIds.map((id) => (
              <p key={id} className="whitespace-pre-wrap text-muted-foreground">
                {
                  state.conversations
                    .find((c) => c.id === source.groupId)
                    ?.messages.find((m) => m.id === id)?.body
                }
              </p>
            ))}
            <MessageResources references={source.references} />
          </div>
        ) : (
          <p key={i}>来源当前不可访问。</p>
        ),
      )}
    </div>
  );
}
function CandidateEditor({ id, onClose }: { id: string; onClose: () => void }) {
  const { store, state } = useDemo(),
    action = useAction();
  const c = state.candidates.find((c) => c.id === id)!;
  const [draft, setDraft] = useState({
      domainId: c.domainId,
      conclusion: c.conclusion,
      evidence: c.evidence,
      scope: c.scope,
      example: c.example,
      questions: c.questions.join("\n"),
      format: c.format ?? "fragment",
    }),
    [reason, setReason] = useState(""),
    [merge, setMerge] = useState("");
  const domain = state.domains.find((d) => d.id === draft.domainId),
    entry = state.knowledge.find((k) => k.domainId === draft.domainId),
    document =
      entry &&
      state.documents.find(
        (d) => d.id === entry.documentId && store.canReadDocument(d),
      ),
    previous =
      entry && store.canViewKnowledge(entry.id)
        ? entry.versions.at(-1)
        : undefined;
  const permitted = store.canViewCandidate(c),
    editable =
      permitted &&
      c.status === "pending" &&
      Boolean(domain && !domain.archived) &&
      store.canMaintainDomain(draft.domainId) &&
      (!entry || Boolean(document));
  const sources = c.sources;
  const preview = knowledgeBody({
    ...c,
    ...draft,
    version: c.base + 1,
    questions: draft.questions.split("\n").filter(Boolean),
    fragments: c.knowledgeApplied
      ? previous?.fragments
      : draft.format === "fragment"
        ? [
            ...(previous?.fragments ?? []),
            {
              id: c.id,
              title: "讨论片段 " + ((previous?.fragments?.length ?? 0) + 1),
              text: draft.conclusion,
              sources,
            },
          ]
        : previous?.fragments,
  });
  return (
    <Modal
      title="知识更新候选"
      open={permitted}
      onClose={onClose}
      description="合成提炼，来源可追溯；确认更新检查文档与 Skill 基础版本。"
    >
      <div className="space-y-4">
        <div className="flex flex-wrap gap-2">
          <Badge variant="secondary">{c.status}</Badge>
          <Badge variant="secondary">{c.change}</Badge>
          <Badge variant="secondary">
            基础知识 v{c.base} / 文档 v{c.documentBase} / Skill v{c.skillBase}
          </Badge>
        </div>
        <p className="rounded-lg bg-muted p-3 text-xs leading-6">{c.reason}</p>
        <Selection
          label="归属领域"
          value={draft.domainId}
          onChange={async (domainId) => {
            if (
              await action.run(() =>
                store.assignCandidateDomain(c.id, domainId),
              )
            )
              setDraft({ ...draft, domainId });
          }}
          options={[
            { value: "", label: "请选择已有领域" },
            ...state.domains
              .filter((d) => !d.archived)
              .map((d) => ({ value: d.id, label: d.name })),
          ]}
        />
        {domain && (
          <p className="text-xs text-muted-foreground">
            更新策略：{policyNames[domain.policy]}；自动生效不等于自动授权 Agent
            或公开发布。
          </p>
        )}
        <Selection
          label="记录形式"
          value={draft.format}
          onChange={(format) =>
            setDraft({ ...draft, format: format as "document" | "fragment" })
          }
          options={[
            { value: "fragment", label: "领域文档中的知识片段" },
            { value: "document", label: "整理完整知识文档" },
          ]}
        />
        <Field label="核心结论">
          <Textarea
            rows={4}
            disabled={c.knowledgeApplied}
            value={draft.conclusion}
            onChange={(e) => setDraft({ ...draft, conclusion: e.target.value })}
          />
        </Field>
        <Field label="证据与依据">
          <Textarea
            disabled={c.knowledgeApplied}
            value={draft.evidence}
            onChange={(e) => setDraft({ ...draft, evidence: e.target.value })}
          />
        </Field>
        <Field label="适用范围">
          <Input
            disabled={c.knowledgeApplied}
            value={draft.scope}
            onChange={(e) => setDraft({ ...draft, scope: e.target.value })}
          />
        </Field>
        <Field label="使用示例">
          <Textarea
            disabled={c.knowledgeApplied}
            value={draft.example}
            onChange={(e) => setDraft({ ...draft, example: e.target.value })}
          />
        </Field>
        <Field label="未解决问题（每行一个）">
          <Textarea
            disabled={c.knowledgeApplied}
            value={draft.questions}
            onChange={(e) => setDraft({ ...draft, questions: e.target.value })}
          />
        </Field>
        <h3 className="text-sm font-semibold">当前文档到候选的差异</h3>
        <Diff
          before={
            c.applied && document
              ? (state.revisions[document.id]?.find(
                  (v) => v.revision === c.applied!.from,
                )?.body ?? "")
              : (document?.body ?? "")
          }
          after={
            c.applied && document
              ? (state.revisions[document.id]?.find(
                  (v) => v.revision === c.applied!.to,
                )?.body ?? preview)
              : preview
          }
        />
        <Sources sources={sources} />
        {action.message && (
          <p role="status" className="text-sm">
            {action.message}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            disabled={!editable || action.busy}
            onClick={() =>
              action.run(
                () =>
                  store.applyCandidate(
                    c.id,
                    {
                      ...draft,
                      questions: draft.questions.split("\n").filter(Boolean),
                    },
                    true,
                  ),
                "知识与 Skill 已更新，保留原身份与版本历史。",
              )
            }
          >
            确认更新知识与 Skill
          </Button>
          <Button
            variant="outline"
            disabled={!editable || action.busy || c.knowledgeApplied}
            onClick={() =>
              action.run(
                () =>
                  store.applyCandidate(
                    c.id,
                    {
                      ...draft,
                      questions: draft.questions.split("\n").filter(Boolean),
                    },
                    false,
                  ),
                "知识已更新，Skill 仍待审核。",
              )
            }
          >
            仅确认知识
          </Button>
          <Button
            variant="outline"
            disabled={!editable}
            onClick={() =>
              action.run(
                () => store.rebaseCandidate(c.id),
                "已读取新基础版本，请再次检查差异。",
              )
            }
          >
            重新读取基础版本
          </Button>
        </div>
        {c.status === "pending" && (
          <>
            <Field label="驳回理由">
              <Textarea
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>
            <Button
              variant="outline"
              disabled={action.busy || !reason.trim()}
              onClick={() =>
                action.run(() => store.rejectCandidate(c.id, reason))
              }
            >
              驳回候选
            </Button>
            <Selection
              label="合并重复候选"
              value={merge}
              onChange={setMerge}
              options={[
                { value: "", label: "选择同领域同结论候选" },
                ...state.candidates
                  .filter(
                    (v) =>
                      v.id !== c.id &&
                      v.status === "pending" &&
                      v.domainId === c.domainId &&
                      v.conclusion === c.conclusion &&
                      store.canViewCandidate(v),
                  )
                  .map((v) => ({ value: v.id, label: v.id.slice(0, 8) })),
              ]}
            />
            <Button
              variant="outline"
              disabled={!merge || !editable}
              onClick={() =>
                action.run(() => store.mergeCandidates(c.id, merge))
              }
            >
              合并来源，保留当前候选
            </Button>
          </>
        )}
      </div>
    </Modal>
  );
}
export function KnowledgePage() {
  const { store, state } = useDemo(),
    action = useAction(),
    params = useSearchParams();
  const [tab, setTab] = useState(
      params.get("candidate")
        ? "pending"
        : params.get("skill")
          ? "skills"
          : params.get("knowledge")
            ? "knowledge"
            : "domains",
    ),
    [query, setQuery] = useState(""),
    [page, setPage] = useState(1),
    [domainDraft, setDomainDraft] = useState<KnowledgeDomain | null>(null),
    [skillDraft, setSkillDraft] = useState<Pick<
      Skill,
      "id" | "name" | "description" | "instruction" | "domainId" | "version"
    > | null>(null),
    [skillKnowledge, setSkillKnowledge] = useState<string[]>([]);
  const [candidateId, setCandidateId] = useState(""),
    [knowledgeId, setKnowledgeId] = useState(""),
    [skillId, setSkillId] = useState(""),
    [version, setVersion] = useState<number>(),
    [feedback, setFeedback] = useState("");
  const chosenCandidate = state.candidates.find(
    (c) =>
      c.id === (candidateId || params.get("candidate")) &&
      store.canViewCandidate(c),
  );
  const knowledge = state.knowledge.find(
      (k) =>
        k.id === (knowledgeId || params.get("knowledge")) &&
        store.canViewKnowledge(k.id),
    ),
    skill = state.skills.find(
      (s) =>
        s.id === (skillId || params.get("skill")) && store.canViewSkill(s.id),
    );
  const kv = knowledge?.versions.find(
      (v) =>
        v.version ===
        (version ??
          (!knowledgeId
            ? Number(params.get("version")) || undefined
            : undefined) ??
          knowledge.versions.at(-1)?.version),
    ),
    sv = skill?.versions.find(
      (v) =>
        v.version ===
        (version ??
          (!skillId ? Number(params.get("version")) || undefined : undefined) ??
          skill.version),
    );
  const filtered =
    state.scenario === "empty"
      ? []
      : tab === "domains"
        ? state.domains.filter((d) =>
            (d.name + " " + d.aliases.join(" ")).includes(query),
          )
        : tab === "knowledge"
          ? state.knowledge.filter(
              (k) => store.canViewKnowledge(k.id) && k.title.includes(query),
            )
          : tab === "skills"
            ? state.skills.filter(
                (s) => store.canViewSkill(s.id) && s.name.includes(query),
              )
            : state.candidates.filter(
                (c) =>
                  store.canViewCandidate(c) &&
                  (c.conclusion + c.reason).includes(query),
              );
  function newDomain() {
    setDomainDraft({
      id: crypto.randomUUID(),
      name: "",
      aliases: [],
      description: "",
      maintainers: [state.actorId],
      policy: "review",
      archived: false,
      version: 0,
    });
  }
  function newSkill() {
    const domain = state.domains.find(
      (d) => !d.archived && store.canMaintainDomain(d.id),
    );
    setSkillDraft({
      id: "skill-" + crypto.randomUUID(),
      domainId: domain?.id ?? "",
      name: "",
      description: "",
      instruction: "",
      version: 0,
    });
    setSkillKnowledge([]);
  }
  return (
    <ModulePage
      title="知识记忆"
      description="按领域持续积累知识，保留来源、矛盾与版本；从可复用流程升级 Skill，而不是每轮讨论重新创建。"
      keepFailure={Boolean(chosenCandidate || domainDraft || skillDraft)}
      message={action.message}
      actions={
        <>
          <Button
            size="sm"
            variant="outline"
            disabled={!store.canManage()}
            onClick={newDomain}
          >
            <Plus className="size-4" />
            新建领域
          </Button>
          <Button
            size="sm"
            disabled={!state.domains.some((d) => store.canMaintainDomain(d.id))}
            onClick={newSkill}
          >
            <Sparkles className="size-4" />
            新建 Skill
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        {[
          ["领域", state.domains.length],
          [
            "可查看知识",
            state.knowledge.filter((k) => store.canViewKnowledge(k.id)).length,
          ],
          [
            "可查看 Skill",
            state.skills.filter((s) => store.canViewSkill(s.id)).length,
          ],
          [
            "待处理",
            state.candidates.filter(
              (c) => c.status === "pending" && store.canViewCandidate(c),
            ).length,
          ],
        ].map(([label, value]) => (
          <div key={label} className="rounded-xl border bg-card p-4">
            <p className="text-xs text-muted-foreground">{label}</p>
            <p className="mt-2 text-xl font-semibold">{value}</p>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap gap-2 border-b pb-3">
        {[
          ["domains", "领域"],
          ["knowledge", "知识"],
          ["skills", "Skill"],
          ["pending", "待处理"],
        ].map(([value, label]) => (
          <Button
            key={value}
            size="sm"
            className="transition-none"
            variant={tab === value ? "default" : "ghost"}
            aria-pressed={tab === value}
            onClick={() => {
              setTab(value);
              setPage(1);
            }}
          >
            {label}
          </Button>
        ))}
      </div>
      <Field label="搜索知识记忆">
        <Input
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setPage(1);
          }}
          placeholder="名称、别名或待处理结论"
        />
      </Field>
      {!filtered.length ? (
        <ModuleEmpty title="暂无匹配记录" />
      ) : (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {filtered.slice((page - 1) * 8, page * 8).map((item) => {
            if (tab === "domains") {
              const d = item as KnowledgeDomain;
              return (
                <button
                  key={d.id}
                  className="rounded-xl border bg-card p-4 text-left space-y-3 hover:border-primary"
                  onClick={() => setDomainDraft(structuredClone(d))}
                >
                  <div className="flex items-center gap-2">
                    <Layers className="size-4 text-primary" />
                    <span className="font-semibold text-sm">{d.name}</span>
                  </div>
                  <p className="text-xs text-muted-foreground leading-6">
                    {d.description}
                  </p>
                  <Badge variant="secondary">
                    {d.archived ? "已归档" : policyNames[d.policy]}
                  </Badge>
                  <p className="text-xs text-muted-foreground">
                    别名：{d.aliases.join("、") || "无"} · v{d.version}
                  </p>
                </button>
              );
            }
            if (tab === "knowledge") {
              const k = state.knowledge.find((k) => k.id === item.id)!;
              return (
                <button
                  key={k.id}
                  className="rounded-xl border bg-card p-4 text-left space-y-3 hover:border-primary"
                  onClick={() => {
                    setKnowledgeId(k.id);
                    setVersion(undefined);
                  }}
                >
                  <div className="flex gap-2">
                    <BookOpen className="size-4 text-primary" />
                    <span className="font-semibold text-sm">{k.title}</span>
                  </div>
                  <Badge variant="secondary">
                    {k.status === "active" ? "已生效" : "已停用"} · v
                    {k.versions.at(-1)?.version}
                  </Badge>
                  <p className="text-xs text-muted-foreground">
                    {k.versions.at(-1)?.fragments?.length ?? 0} 个文档片段 ·{" "}
                    {k.versions.at(-1)?.sources.length} 组来源
                  </p>
                </button>
              );
            }
            if (tab === "skills") {
              const s = item as Skill;
              return (
                <button
                  key={s.id}
                  className="rounded-xl border bg-card p-4 text-left space-y-3 hover:border-primary"
                  onClick={() => {
                    setSkillId(s.id);
                    setVersion(undefined);
                  }}
                >
                  <p className="font-semibold text-sm">{s.name}</p>
                  <p className="text-xs leading-6 text-muted-foreground">
                    {s.description}
                  </p>
                  <Badge variant="secondary">
                    {s.builtin ? "内置" : "组织"} ·{" "}
                    {s.status === "active" ? "已启用" : "已停用"} · v{s.version}
                  </Badge>
                </button>
              );
            }
            const c = item as KnowledgeCandidate;
            return (
              <button
                key={c.id}
                className="rounded-xl border bg-card p-4 text-left space-y-3 hover:border-primary"
                onClick={() => setCandidateId(c.id)}
              >
                <Badge variant="secondary">
                  {c.status === "pending" ? "待处理" : "已处理"} · {c.change}
                </Badge>
                <p className="line-clamp-3 text-sm">{c.conclusion}</p>
                <p className="text-xs leading-6 text-muted-foreground">
                  {c.reason}
                </p>
              </button>
            );
          })}
        </div>
      )}
      <ListPager page={page} total={filtered.length} onChange={setPage} />
      <p className="text-xs text-muted-foreground">
        设计预览 · 提炼与分类为规则演示，不使用真实模型；内存状态随刷新重置。
      </p>
      <Sheet
        open={Boolean(domainDraft)}
        onOpenChange={(open) => {
          if (!open) setDomainDraft(null);
        }}
      >
        <SheetContent
          side="right"
          className="w-full sm:max-w-lg overflow-y-auto p-6"
        >
          <SheetTitle>领域详情</SheetTitle>
          <SheetDescription>
            稳定领域 ID，修改名称不改变知识及 Skill 关联。
          </SheetDescription>
          {domainDraft && (
            <div className="mt-6 space-y-4">
              <Field label="领域名称">
                <Input
                  value={domainDraft.name}
                  onChange={(e) =>
                    setDomainDraft({ ...domainDraft, name: e.target.value })
                  }
                />
              </Field>
              <Field label="领域别名（逗号分隔）">
                <Input
                  value={domainDraft.aliases.join(",")}
                  onChange={(e) =>
                    setDomainDraft({
                      ...domainDraft,
                      aliases: e.target.value.split(/[,，]/),
                    })
                  }
                />
              </Field>
              <Field label="领域说明">
                <Textarea
                  value={domainDraft.description}
                  onChange={(e) =>
                    setDomainDraft({
                      ...domainDraft,
                      description: e.target.value,
                    })
                  }
                />
              </Field>
              <Selection
                label="自动更新策略"
                value={domainDraft.policy}
                onChange={(policy) =>
                  setDomainDraft({
                    ...domainDraft,
                    policy: policy as KnowledgeDomain["policy"],
                  })
                }
                options={Object.entries(policyNames).map(([value, label]) => ({
                  value,
                  label,
                }))}
              />
              <Checks
                label="领域维护者"
                values={domainDraft.maintainers}
                onChange={(maintainers) =>
                  setDomainDraft({ ...domainDraft, maintainers })
                }
                options={state.members.filter(
                  (m) => m.kind === "human" && m.status === "active",
                )}
              />
              <label className="flex gap-2 text-xs">
                <input
                  type="checkbox"
                  checked={domainDraft.archived}
                  onChange={(e) =>
                    setDomainDraft({
                      ...domainDraft,
                      archived: e.target.checked,
                    })
                  }
                />
                归档领域（停止自动匹配及后续 Skill 使用）
              </label>
              <p className="text-xs leading-6 text-muted-foreground">
                全自动仍会阻止矛盾、未解决问题、过期版本和来源权限不匹配；新增领域需要明确确认。
              </p>
              {action.message && <p role="status">{action.message}</p>}
              <Button
                disabled={
                  !store.canMaintainDomain(domainDraft.id) || action.busy
                }
                onClick={async () => {
                  if (await action.run(() => store.saveDomain(domainDraft)))
                    setDomainDraft(null);
                }}
              >
                保存领域设置
              </Button>
              <div className="space-y-2 text-xs">
                {state.knowledge
                  .filter(
                    (k) =>
                      k.domainId === domainDraft.id &&
                      store.canViewKnowledge(k.id),
                  )
                  .map((k) => (
                    <SafeLink
                      key={k.id}
                      href={`/workspace/knowledge?knowledge=${k.id}`}
                      onNavigate={() => setDomainDraft(null)}
                      className="block text-primary underline"
                    >
                      知识：{k.title}
                    </SafeLink>
                  ))}
              </div>
            </div>
          )}
        </SheetContent>
      </Sheet>
      {chosenCandidate && (
        <CandidateEditor
          key={chosenCandidate.id}
          id={chosenCandidate.id}
          onClose={() => setCandidateId("closed")}
        />
      )}
      <Modal
        open={Boolean(
          knowledge &&
          kv &&
          store.canViewKnowledge(knowledge.id, undefined, kv.version),
        )}
        title={knowledge?.title ?? "知识详情"}
        onClose={() => setKnowledgeId("closed")}
        description="知识使用既有文档资源；历史快照只读，恢复生成新版本。"
      >
        {knowledge && kv && (
          <div className="space-y-4">
            <Selection
              label="知识版本"
              value={String(kv.version)}
              onChange={(v) => setVersion(Number(v))}
              options={[...knowledge.versions].reverse().map((v) => ({
                value: String(v.version),
                label: `v${v.version}`,
              }))}
            />
            <Markdown source={knowledgeBody(kv)} />
            <Sources sources={kv.sources} />
            {kv.questions.length > 0 && (
              <TaskLauncher
                label="将未解决问题转为任务"
                documentId={knowledge.documentId}
                conversationId={kv.sources[0]?.groupId}
                initialInstruction={kv.questions.join("\n")}
              />
            )}
            <Diff
              before={
                knowledge.versions.find((v) => v.version === kv.version - 1)
                  ? knowledgeBody(
                      knowledge.versions.find(
                        (v) => v.version === kv.version - 1,
                      )!,
                    )
                  : ""
              }
              after={knowledgeBody(kv)}
            />
            <SafeLink
              href={`/workspace/documents/${knowledge.documentId}`}
              className="text-primary underline text-sm"
            >
              打开知识文档草稿
            </SafeLink>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  action.run(
                    () => store.feedbackKnowledge(knowledge.id, true),
                    "已记录有帮助的演示反馈。",
                  )
                }
              >
                有帮助（{knowledge.helpful}）
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={!store.canMaintainDomain(knowledge.domainId)}
                onClick={() =>
                  action.run(() =>
                    store.setKnowledgeStatus(
                      knowledge.id,
                      knowledge.status === "active" ? "disabled" : "active",
                    ),
                  )
                }
              >
                {knowledge.status === "active" ? "停用知识" : "恢复使用知识"}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={
                  !store.canMaintainDomain(knowledge.domainId) ||
                  kv.version === knowledge.versions.at(-1)?.version
                }
                onClick={() => {
                  if (window.confirm("恢复历史内容并创建新版本？"))
                    void action.run(() =>
                      store.restoreKnowledge(knowledge.id, kv.version),
                    );
                }}
              >
                恢复为新版本
              </Button>
            </div>
            <Field label="需纠正的内容">
              <Textarea
                value={feedback}
                onChange={(e) => setFeedback(e.target.value)}
              />
            </Field>
            <Button
              variant="outline"
              disabled={!feedback.trim()}
              onClick={() =>
                action.run(
                  () => store.feedbackKnowledge(knowledge.id, false, feedback),
                  "已创建纠正候选，尚未覆盖正式知识。",
                )
              }
            >
              提交纠正反馈
            </Button>
            {action.message && <p role="status">{action.message}</p>}
          </div>
        )}
      </Modal>
      <Modal
        open={Boolean(
          skill && sv && store.canViewSkill(skill.id, undefined, sv.version),
        )}
        title={skill?.name ?? "Skill 详情"}
        onClose={() => setSkillId("closed")}
        description="版本化操作指南，不授予工具权限；新 Skill 需在 Agent 配置中明确启用。"
      >
        {skill && sv && (
          <div className="space-y-4">
            <Selection
              label="Skill 版本"
              value={String(sv.version)}
              onChange={(v) => setVersion(Number(v))}
              options={[...skill.versions].reverse().map((v) => ({
                value: String(v.version),
                label: `v${v.version}`,
              }))}
            />
            <pre className="rounded-lg border p-3 text-xs whitespace-pre-wrap break-words">{`---\nname: ${skill.id}\ndescription: ${JSON.stringify(skill.description)}\n---\n\n${sv.instruction}`}</pre>
            <MessageResources
              citations={sv.knowledge.map((k) => ({ kind: "knowledge", ...k }))}
            />
            <Diff
              before={
                skill.versions.find((v) => v.version === sv.version - 1)
                  ?.instruction ?? ""
              }
              after={sv.instruction}
            />
            {!skill.builtin &&
              store.canMaintainDomain(skill.domainId ?? "") && (
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setSkillDraft({
                        id: skill.id,
                        name: skill.name,
                        description: skill.description,
                        instruction: skill.instruction,
                        domainId: skill.domainId,
                        version: skill.version,
                      });
                      setSkillKnowledge(
                        skill.versions.at(-1)!.knowledge.map((k) => k.id),
                      );
                      setSkillId("closed");
                    }}
                  >
                    编辑 Skill
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() =>
                      action.run(() =>
                        store.setSkillStatus(
                          skill.id,
                          skill.status === "active" ? "disabled" : "active",
                        ),
                      )
                    }
                  >
                    {skill.status === "active" ? "停用 Skill" : "启用 Skill"}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={sv.version === skill.version}
                    onClick={() => {
                      if (window.confirm("恢复 Skill 历史内容并创建新版本？"))
                        void action.run(() =>
                          store.restoreSkill(skill.id, sv.version),
                        );
                    }}
                  >
                    恢复 Skill 新版本
                  </Button>
                </div>
              )}
            {action.message && <p role="status">{action.message}</p>}
          </div>
        )}
      </Modal>
      <Modal
        open={Boolean(skillDraft)}
        title="编辑组织 Skill"
        onClose={() => setSkillDraft(null)}
      >
        {skillDraft && (
          <div className="space-y-4">
            <Selection
              label="Skill 所属领域"
              value={skillDraft.domainId ?? ""}
              onChange={(domainId) => {
                setSkillDraft({ ...skillDraft, domainId });
                setSkillKnowledge([]);
              }}
              options={state.domains
                .filter((d) => !d.archived && store.canMaintainDomain(d.id))
                .map((d) => ({ value: d.id, label: d.name }))}
            />
            <Field label="Skill 名称">
              <Input
                value={skillDraft.name}
                onChange={(e) =>
                  setSkillDraft({ ...skillDraft, name: e.target.value })
                }
              />
            </Field>
            <Field label="使用场景与说明">
              <Textarea
                value={skillDraft.description}
                onChange={(e) =>
                  setSkillDraft({ ...skillDraft, description: e.target.value })
                }
              />
            </Field>
            <Field label="步骤、检查项、边界与示例">
              <Textarea
                rows={8}
                value={skillDraft.instruction}
                onChange={(e) =>
                  setSkillDraft({ ...skillDraft, instruction: e.target.value })
                }
              />
            </Field>
            <Checks
              label="引用知识（固定版本）"
              values={skillKnowledge}
              onChange={setSkillKnowledge}
              options={state.knowledge
                .filter(
                  (k) =>
                    k.domainId === skillDraft.domainId &&
                    store.canReadKnowledge(k.id),
                )
                .map((k) => ({ id: k.id, name: k.title }))}
            />
            {action.message && <p role="status">{action.message}</p>}
            <Button
              disabled={action.busy}
              onClick={async () => {
                if (
                  await action.run(() =>
                    store.saveSkill(skillDraft, skillKnowledge),
                  )
                )
                  setSkillDraft(null);
              }}
            >
              保存 Skill 新版本
            </Button>
          </div>
        )}
      </Modal>
    </ModulePage>
  );
}
