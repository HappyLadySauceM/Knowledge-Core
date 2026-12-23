export type User = {
  is_owner: boolean;
  security_version: number;
  id: string;
  // Optional sign-in username; an empty string means the account has none.
  // 可选的用户名登录标识；空字符串表示账号没有用户名。
  username: string;
  email: string;
  display_name: string;
  must_change_password: boolean;
};
export type Article = {
  autosave?: boolean;
  properties?: string;
  cover_position: string;
  minutes?: number;
  cover: string;
  summary: string;
  featured: number;
  closed: boolean;
  published_at: string | null;
  id: string;
  title: string;
  slug: string;
  body: string;
  category: string;
  tags: string[] | null;
  revision: number;
  published_revision: number;
  version: number;
};
export type Site = {
  registration_closed: boolean;
  social_links?: Social[] | null;
  avatar: string;
  nickname: string;
  bio: string;
  slogan: string;
  subtitle: string;
  announcement: string;
  github: string;
  website: string;

  closed: boolean;
  icon: string;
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
export type Term = {
  color: string;
  icon: string;
  priority: number;
  kind: "categories" | "tags";
  slug: string;
  name: string;
};
export type Comment = {
  username?: string;
  has_avatar?: boolean;
  website?: string;
  website_name?: string;
  title?: string;
  id: string;
  article_id: string;
  nickname: string;
  body: string;
  reply: string;
  created_at: string;
  status: "approved" | "rejected" | "pending";
};

export type Social = {
  platform:
    | "email"
    | "weibo"
    | "facebook"
    | "rss"
    | "github"
    | "bilibili"
    | "douyin"
    | "cc"
    | "website"
    | "custom";
  label: string;
  url: string;
  enabled: boolean;
};
