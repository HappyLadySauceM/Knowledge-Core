export type User = {
  id: string;
  // Optional sign-in username; an empty string means the account has none.
  // 可选的用户名登录标识；空字符串表示账号没有用户名。
  username: string;
  email: string;
  display_name: string;
  must_change_password: boolean;
};
export type Organization = {
  id: string;
  name: string;
  role: "owner" | "admin" | "member";
};
export type Article = {
  id: string;
  organization_id: string;
  owner_id: string;
  editor_id?: string;
  editor_agent_id?: string;
  title: string;
  slug: string;
  body: string;
  category: string;
  tags: string[] | null;
  visibility: "private" | "organization";
  revision: number;
  published_revision: number;
  version: number;
};
export type Draft = Pick<
  Article,
  "title" | "slug" | "body" | "category" | "visibility"
> & { tags: string[] };
export type Proposal = {
  id: string;
  article_id: string;
  author_id: string;
  agent_id?: string;
  title: string;
  body: string;
  category?: string;
  tags?: string[];
  base_revision: number;
  status: "pending" | "accepted" | "rejected";
  reviewed_by?: string;
  reviewed_at?: string;
  rejection_reason?: string;
};
export type Site = {
  title: string;
  description: string;
  logo_asset_id: string;
  brand_color: string;
  theme: "system" | "light" | "dark";
  seo_title: string;
  seo_description: string;
  share_image_asset_id: string;
  version: number;
};
export type Asset = {
  id: string;
  owner_id: string;
  name: string;
  mime: string;
  kind: "image" | "document" | "archive" | "other";
  visibility: "private" | "public";
  size: number;
  generation: number;
  digest: string;
};
export type AssetReference = {
  kind: string;
  id: string;
  slot: string;
  title: string;
  public: boolean;
};
export type Upload = { id: string; asset_id: string; expires_at: number };
export type Member = {
  id: string;
  user_id: string;
  email: string;
  display_name: string;
  role: "owner" | "admin" | "member";
  status: "active" | "suspended";
  department_ids: string[];
  primary_department_id: string;
};
export type Department = {
  id: string;
  parent_id: string;
  name: string;
  sort_order: number;
};
export type Invitation = {
  id: string;
  email: string;
  role: "admin" | "member";
  expires_at: number;
};
export type ModelConnection = {
  id: string;
  name: string;
  protocol: "openai" | "anthropic" | "gemini";
  base_url: string;
  models: string[];
  key_configured: boolean;
  version: number;
};
export type AgentConfiguration = {
  skill_ids: string[] | null;
  id: string;
  name: string;
  duty: string;
  prompt: string;
  connection_id: string;
  model: string;
  enabled: boolean;
  version: number;
};
export type TaskDelegation = {
  kind: "document" | "attachment";
  action: string;
  mode: string;
  targets: string[];
  document_references: string[];
  asset_references: string[];
  replacement_asset_id: string;
  allow_public_replacement: boolean;
};
export type TaskMessageSource = { group_id: string; message_id: string };
export type TaskRequest = {
  message_source?: TaskMessageSource;
  agent_id: string;
  title: string;
  instruction: string;
  delegation: TaskDelegation;
};
export type TaskOperation = {
  id: string;
  name: string;
  target_id: string;
  target_kind: string;
  action: string;
  result: string;
  revision: number;
  version: number;
  generation: number;
  created_at: string;
};
export type TaskArtifact = {
  imported_asset_id?: string;
  id: string;
  name: string;
  arguments: string;
  created_at: string;
};
export type TaskRun = {
  id: string;
  task_id: string;
  status: string;
  number: number;
  created_at: string;
  started_at: string;
  finished_at: string;
  output?: string;
  failure?: string;
  snapshot?: {
    skills: {
      id: string;
      name: string;
      revision: number;
      knowledge: {
        id: string;
        revision: number;
        document_id: string;
        document_revision: number;
      }[];
    }[];
    message_source?: TaskMessageSource;
    agent: {
      agent_id: string;
      connection_id: string;
      name: string;
      prompt: string;
      model: string;
      agent_version: number;
      connection_version: number;
    };
    documents: Article[];
    assets: Asset[];
  };
  operations?: TaskOperation[];
  artifacts?: TaskArtifact[];
};
export type TaskRecord = Omit<TaskRequest, "delegation"> & {
  delegation: Omit<
    TaskDelegation,
    "targets" | "document_references" | "asset_references"
  > & {
    targets: string[] | null;
    document_references: string[] | null;
    asset_references: string[] | null;
  };
  id: string;
  organization_id: string;
  initiator_id: string;
  created_at: string;
  latest: TaskRun | null;
};
export type ScheduleTiming = {
  kind: "once" | "daily" | "weekly";
  clock: string;
  at: string;
  weekday: number;
};
export type Schedule = {
  id: string;
  task_id: string;
  initiator_id: string;
  agent_id: string;
  title: string;
  status: string;
  version: number;
  timing: ScheduleTiming;
  next_at: string;
  created_at: string;
};
export type ScheduleTrigger = {
  run_id: string;
  outcome: string;
  reason: string;
  scheduled_at: string;
  processed_at: string;
};
export type Page<T> = {
  items: T[];
  total: number;
  offset: number;
  limit: number;
};
