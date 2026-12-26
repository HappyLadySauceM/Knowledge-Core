"use client";

import dynamic from "next/dynamic";

// The homepage shares routes with articles and custom pages. Load parsers only for rendered formats.
// 首页与文章、自定义页面共用路由，仅在渲染对应格式时加载解析器。
export const Markdown = dynamic(() =>
  import("./markdown").then((m) => m.Markdown),
);
export const ProjectFrame = dynamic(() =>
  import("./project-frame").then((m) => m.ProjectFrame),
);
