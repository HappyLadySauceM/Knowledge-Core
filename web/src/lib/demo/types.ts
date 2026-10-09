export type Scenario =
  "normal" | "empty" | "loading" | "forbidden" | "conflict" | "failure";
export type Document = {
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
  edited_by?: string;
  edit_source?: "human" | "agent" | "proposal";
  source_run?: string;
};
export type Proposal = {
  id: string;
  document_id: string;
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
  documents: Document[];
  published: Record<string, Document>;
  revisions: Record<string, Document[]>;
  proposals: Record<string, Proposal[]>;
  scenario: Scenario;
} & WorkspaceState;
export type Draft = Pick<
  Document,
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
  documents: string[];
  files: string[];
  skills: string[];
  sandbox: "unavailable" | "demo";
  retainWorkspace?: boolean;
  workspaceNumber?: number;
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
  revision: number;
  versions: AssetVersion[];
};
export type AssetVersion = {
  revision: number;
  name: string;
  kind: AssetKind;
  size: number;
  mime: string;
  preview?: string;
  text?: string;
};
export type Folder = {
  id: string;
  name: string;
  parent: string;
  kind?: "system" | "agent" | "run";
  agent?: string;
  run?: string;
};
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
  document: string;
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
  document: string;
  files: string[];
  mode: "edit" | "proposal";
  skill: string;
  requiresCommand: boolean;
  source: "manual" | "schedule";
  scheduleId?: string;
  retention?: "inherit" | "cleanup" | "retain";
};
export type TaskInput = Pick<
  Task,
  "title" | "instruction" | "agent" | "conversation" | "document" | "files"
> &
  Partial<Pick<Task, "mode" | "skill" | "requiresCommand" | "retention">>;
export type RunStatus =
  | "queued"
  | "running"
  | "succeeded"
  | "failed"
  | "cancelled"
  | "conflicted"
  | "blocked";
export type TaskRun = {
  id: string;
  taskId: string;
  attempt: number;
  base: number;
  status: RunStatus;
  logs: string[];
  startedAt: string;
  endedAt?: string;
  result?: string;
  takenOver?: boolean;
  workspace: {
    document?: Document;
    files: { id: string; revision: number; name: string }[];
  };
  output?: {
    title: string;
    body: string;
    attachments: {
      name: string;
      mime: string;
      text: string;
      imported?: string;
    }[];
  };
  proposal?: string;
  directory?: {
    id: string;
    path: string;
    retain: boolean;
    status: "active" | "retained" | "exception" | "cleaned";
    cleanedAt?: string;
  };
};
export type Schedule = {
  id: string;
  actor: string;
  name: string;
  enabled: boolean;
  kind: "once" | "daily" | "weekly";
  date: string;
  time: string;
  weekday: number;
  nextAt: string;
  timezone: "Asia/Shanghai";
  input: TaskInput;
  history: {
    at: string;
    status: "created" | "skipped";
    reason: string;
    taskId?: string;
  }[];
};
export type SiteSettings = {
  title: string;
  description: string;
  logo: string;
  logoRevision: number | null;
  color: string;
  theme: "system" | "light" | "dark";
  seoTitle: string;
  seoDescription: string;
  shareImage: string;
  shareImageRevision: number | null;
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
  runs: TaskRun[];
  schedules: Schedule[];
  site: SiteSettings;
};
