export type Scenario =
  "normal" | "empty" | "loading" | "forbidden" | "conflict" | "failure";
export type Article = {
  id: string;
  organization_id: string;
  owner_id: string;
  title: string;
  slug: string;
  body: string;
  category: string;
  tags: string[];
  visibility: "private" | "organization";
  revision: number;
  published_revision: number;
  version: number;
};
export type Proposal = {
  id: string;
  article_id: string;
  author_id: string;
  title: string;
  body: string;
  base_revision: number;
  status: "pending" | "accepted" | "rejected";
  reviewed_by?: string;
  reviewed_at?: string;
  rejection_reason?: string;
};
export type DemoState = {
  articles: Article[];
  published: Record<string, Article>;
  revisions: Record<string, Article[]>;
  proposals: Record<string, Proposal[]>;
  scenario: Scenario;
} & WorkspaceState;
export type Draft = Pick<
  Article,
  "title" | "slug" | "body" | "category" | "tags" | "visibility"
>;

export type Member = {
  id: string;
  name: string;
  email: string;
  kind: "human" | "agent";
  role: "owner" | "admin" | "member";
  status: "active" | "suspended" | "removed";
  departments: string[];
  primary: string;
};
export type Department = { id: string; name: string; parent: string };
export type Invitation = {
  id: string;
  email: string;
  role: "admin" | "member";
  status: "pending" | "accepted" | "revoked" | "expired";
};
export type Agent = {
  id: string;
  duty: string;
  prompt: string;
  model: string;
  tools: string[];
  articles: string[];
  files: string[];
};
export type AssetKind = "image" | "document" | "archive" | "other";
export type Asset = {
  id: string;
  name: string;
  kind: AssetKind;
  size: number;
  mime: string;
  folder: string;
  owner: string;
  visibility: "private" | "public";
  status: "uploading" | "ready" | "failed" | "cancelled";
  progress: number;
  preview?: string;
};
export type Folder = { id: string; name: string; parent: string };
export type Message = {
  id: string;
  author: string;
  body: string;
  status: "ready" | "replying" | "failed" | "cancelled";
  mentions: string[];
};
export type Conversation = {
  id: string;
  name: string;
  members: string[];
  article: string;
  files: string[];
  messages: Message[];
};
export type Task = {
  id: string;
  title: string;
  instruction: string;
  agent: string;
  actor: string;
  conversation: string;
  article: string;
  files: string[];
  base: number;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  logs: string[];
  result?: string;
  takenOver?: boolean;
};
export type SiteSettings = {
  title: string;
  description: string;
  logo: string;
  color: string;
  theme: "system" | "light" | "dark";
  seoTitle: string;
  seoDescription: string;
  shareImage: string;
};
export type WorkspaceState = {
  actorId: string;
  members: Member[];
  departments: Department[];
  invitations: Invitation[];
  agents: Agent[];
  assets: Asset[];
  folders: Folder[];
  conversations: Conversation[];
  tasks: Task[];
  site: SiteSettings;
};
