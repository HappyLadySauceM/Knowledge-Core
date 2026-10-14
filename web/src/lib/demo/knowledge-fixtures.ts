import { skills } from "./task-policy";
import type {
  KnowledgeDomain,
  KnowledgeEntry,
  KnowledgeVersion,
  Skill,
} from "./types";

export const memoryDocumentId = "knowledge-document-publishing";
export const initialKnowledge: KnowledgeVersion = {
  version: 1,
  conclusion: "文档草稿与发布快照分开，发布需要人类明确操作。",
  evidence: "来自编辑群对发布与审核的讨论。",
  scope: "组织文档发布",
  example: "Agent 保存草稿后，由人类检查素材可见性再发布。",
  questions: ["如何验证每次发布的素材权限？"],
  sources: [
    {
      groupId: "conversation-editorial",
      messageIds: ["message-3"],
      references: [],
    },
  ],
};
export function knowledgeFixtures(owner: string) {
  const domains: KnowledgeDomain[] = [
    {
      id: "publishing",
      name: "文档发布规范",
      aliases: ["发布", "审核", "提案"],
      description: "文档审核、版本与发布流程。",
      maintainers: [owner],
      policy: "review",
      archived: false,
      version: 1,
    },
    {
      id: "assets",
      name: "素材管理",
      aliases: ["图片", "附件", "素材权限"],
      description: "组织附件、版本与可见性规范。",
      maintainers: [owner],
      policy: "review",
      archived: false,
      version: 1,
    },
  ];
  const knowledge: KnowledgeEntry[] = [
    {
      id: "knowledge-publishing",
      domainId: "publishing",
      documentId: memoryDocumentId,
      title: "文档发布规范",
      versions: [initialKnowledge],
      status: "active",
      helpful: 0,
    },
  ];
  const registry: Skill[] = skills.map((s) => ({
    ...s,
    description: s.instruction,
    builtin: true,
    status: "active",
    version: 1,
    versions: [{ version: 1, instruction: s.instruction, knowledge: [] }],
  }));
  registry.push({
    id: "publishing-check",
    name: "发布检查",
    description: "在发布文档前检查草稿版本、审核与素材权限。",
    instruction:
      "读取获授权文档，核对基础版本、检查公开素材，仅在任务明确选择发布时公开；冲突保留结果。",
    domainId: "publishing",
    builtin: false,
    status: "active",
    version: 1,
    versions: [
      {
        version: 1,
        instruction:
          "读取获授权文档，核对基础版本、检查公开素材，仅在任务明确选择发布时公开；冲突保留结果。",
        knowledge: [{ id: "knowledge-publishing", version: 1 }],
      },
    ],
  });
  return {
    domains,
    knowledge,
    skills: registry,
    candidates: [],
    extractions: [],
  };
}
export function knowledgeBody(v: KnowledgeVersion) {
  return `## 核心结论\n\n${v.conclusion}\n\n## 依据\n\n${v.evidence}\n\n## 适用范围\n\n${v.scope}\n\n## 示例\n\n${v.example}\n\n## 未解决问题\n\n${v.questions.map((q) => "- " + q).join("\n")}${v.fragments?.length ? "\n\n## 知识片段\n\n" + v.fragments.map((f) => "### " + f.title + "\n\n" + f.text).join("\n\n") : ""}`;
}
