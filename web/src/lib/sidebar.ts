import type { SidebarItem } from "./api/types";
export const cards = {
  profile: "站主名片",
  tags: "热门标签",
  recent: "最近发布",
  archives: "文章归档",
  stats: "站点统计",
  markdown: "Markdown",
  image: "图片卡片",
  links: "链接列表",
};
export const locations = {
  home: "首页",
  categories: "分类",
  tags: "标签",
  archives: "归档",
};
export const icons = {
  tags: "标签",
  clock: "时钟",
  calendar: "日历",
  star: "星标",
  link: "链接",
  book: "书本",
  user: "用户",
  chart: "统计",
  image: "图片",
  none: "无",
};
export function newCard(type: keyof typeof cards, id: string): SidebarItem {
  return {
    id,
    type,
    title: ["tags", "recent", "archives", "links"].includes(type)
      ? cards[type]
      : "",
    limit: type === "recent" ? 4 : 0,
  };
}
export const defaults = ["profile", "tags", "recent", "archives", "stats"].map(
  (t) => newCard(t as keyof typeof cards, t),
);
