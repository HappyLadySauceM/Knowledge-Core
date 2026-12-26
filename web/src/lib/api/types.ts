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
  seo_title?: string;
  seo_description?: string;
  no_index?: boolean;
  autosave?: boolean;
  properties?: string;
  cover_position: string;
  minutes?: number;
  word_count: number;
  cover: string;
  cover_generation?: number;
  cover_public?: boolean;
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
export type Discovery = {
  no_index?: boolean;
  title_template?: string;
  google_verification?: string;
  bing_verification?: string;
  baidu_verification?: string;
  geo_enabled?: boolean;
  entity?: string;
  author?: string;
  expertise?: string;
  introduction?: string;
  same_as?: string[] | null;
  block_ai?: boolean;
  llms_enabled?: boolean;
  ga_enabled?: boolean;
  measurement_id?: string;
};
export type Site = {
  discovery?: Discovery;
  registration_closed: boolean;
  social_links?: Social[] | null;
  founded_on: string;
  icp_number: string;
  police_number: string;
  copyright: string;
  footer_links: SiteLink[];
  home_animations?: boolean;
  sidebar?: SidebarItem[] | null;
  navigation: SiteLink[] | null;
  bottom_links?: SiteLink[] | null;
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
export type Friend = {
  id: string;
  name: string;
  url: string;
  description?: string;
  avatar?: string;
  category: string;
  priority: number;
  status: "approved" | "pending" | "paused" | "rejected";
  version: number;
  created_at: string;
};

export type SiteLink = {
  icon?: string;
  preview?: boolean;
  group: string;
  label: string;
  url: string;
  page_id?: string;
  hidden?: boolean;
};
export type PageInput = {
  no_index?: boolean;
  title: string;
  slug: string;
  format: "markdown" | "html" | "bundle" | "hero-link";
  layout: "site" | "standalone";
  source: string;
  seo_title?: string;
  seo_description?: string;
};
export type PageSummary = Pick<
  PageInput,
  "slug" | "title" | "layout" | "format" | "seo_description" | "no_index"
> & { id: string; revision: number; created_at: string };
export type PageData = PageSummary & PageInput;
export type ManagedPage = PageData & {
  version: number;
  published_revision?: number;
};

export type SidebarItem = {
  id: string;
  type: keyof typeof import("../sidebar").cards;
  title?: string;
  icon?: string;
  background?: string;
  color?: string;
  end_color?: string;
  image?: string;
  avatar?: string;
  nickname?: string;
  bio?: string;
  github?: string;
  website?: string;
  button?: string;
  url?: string;
  sort?: string;
  category?: string;
  markdown?: string;
  alt?: string;
  disabled?: boolean;
  mobile_only?: boolean;
  desktop_only?: boolean;
  custom?: boolean;
  yearly?: boolean;
  show_date?: boolean;
  limit?: number;
  exclude?: string[];
  hide?: string[];
  tags?: string[];
  links?: { label: string; url: string }[];
};
