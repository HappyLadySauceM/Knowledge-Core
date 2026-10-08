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
};
export type Draft = Pick<
  Article,
  "title" | "slug" | "body" | "category" | "tags" | "visibility"
>;
