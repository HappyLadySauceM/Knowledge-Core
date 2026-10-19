export type KnowledgeDomain = {
  id: string;
  organization_id: string;
  name: string;
  description: string;
  aliases: string[];
  maintainers: string[];
  policy: "review" | "knowledge" | "automatic";
  archived: boolean;
  version: number;
};
export type KnowledgeSource = {
  group_id: string;
  message_ids: string[];
  references: { kind: "document" | "file"; id: string; revision: number }[];
};
export type KnowledgeContent = {
  conclusion: string;
  evidence: string;
  scope: string;
  example: string;
  questions: string[];
  fragments: {
    id: string;
    title: string;
    text: string;
    source_message_ids: string[];
  }[];
};
export type KnowledgeEntry = {
  id: string;
  organization_id: string;
  domain_id: string;
  document_id: string;
  title: string;
  status: "active" | "disabled";
  version: number;
  revision: number;
  document_revision: number;
  helpful: number;
  content: KnowledgeContent;
  sources: KnowledgeSource[];
};
export type KnowledgeSkill = {
  id: string;
  organization_id: string;
  domain_id: string;
  name: string;
  description: string;
  instruction: string;
  status: "active" | "disabled";
  builtin: boolean;
  version: number;
  revision: number;
  knowledge: { id: string; version: number }[];
  sources: KnowledgeSource[];
};
export type KnowledgeCandidate = {
  id: string;
  organization_id: string;
  domain_id: string;
  initiator_id: string;
  change: string;
  reason: string;
  status: string;
  review_reason: string;
  skill_instruction: string;
  content: KnowledgeContent;
  sources: KnowledgeSource[];
  base: {
    knowledge_id: string;
    skill_id: string;
    knowledge: number;
    document: number;
    skill: number;
    domain: number;
  };
  applied: {
    knowledge_id: string;
    skill_id: string;
    knowledge: number;
    document: number;
    skill: number;
    from_document: number;
  };
  version: number;
  knowledge_applied: boolean;
  edited: boolean;
  skill_edited: boolean;
};
export type KnowledgeVersion = {
  version: number;
  document_revision: number;
  content: KnowledgeContent;
};
export type KnowledgeFeedback = {
  id: string;
  actor_id: string;
  reason: string;
  candidate_id: string;
  revision: number;
  helpful: boolean;
  created_at: number;
};
export const emptyKnowledgeContent: KnowledgeContent = {
  conclusion: "",
  evidence: "",
  scope: "",
  example: "",
  questions: [],
  fragments: [],
};
export type KnowledgeExtraction = {
  id: string;
  group_id: string;
  initiator_id: string;
  agent_id: string;
  run_id: string;
  trigger: string;
  status: string;
  failure: string;
  after: number;
  through: number;
  version: number;
  message_ids: string[];
  candidate_ids: string[];
  created_at: number;
  finished_at: number;
};
export type KnowledgeExtractionConfiguration = {
  agent_id: string;
  updated_by: string;
  version: number;
};
export type KnowledgeQuietWindow = {
  group_id: string;
  authorizer_id: string;
  enabled: boolean;
  version: number;
};
