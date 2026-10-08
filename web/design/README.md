# 首批界面与设计规范

2026-10-08 交付：Next.js / React 可交互设计稿，四个关键页面，蓝色＋中性灰，浅深色同时实现。
工作台采用协作工具的明确分区，公开博客突出阅读；没有 Agent、聊天或文件上传的假功能入口。

## 设计令牌

| 项目 | 浅色 | 深色 |
| --- | --- | --- |
| 主色 | `#2563EB` | `#60A5FA` |
| 背景 | `#F7F8FA` | `#101216` |
| 面板 | `#FFFFFF` | `#191C22` |
| 主文字 | `#172033` | `#ECF0F7` |
| 次文字 | `#647084` | `#A5AFC0` |
| 边界 | `#E1E6EF` | `#303743` |

系统中文无衬线字体，代码用系统等宽字体；无在线字体依赖。
间距以 4px 为基准，主要控件 36px，常规圆角 8px。焦点采用主色 2px 清晰边界；
状态同时使用文字及图标。Markdown 18px / 1.85 行高，正文最大宽度 720px。

## 页面行为

- 博客：64px 导航、站点介绍、精选阅读、分类、关键词检索和每页八篇的文章索引。
- 阅读：公开快照、分类标签、正文与代码复制；宽屏右侧目录，内容与编辑预览共用安全渲染。
- 文章索引：224px 侧栏、56px 顶栏、状态筛选、搜索、分类及分页；版本和状态来自演示数据。
- 编辑：标题和独立保存/发布操作；正文编辑、预览、桌面分屏；属性/提案/历史放入右侧 288px 面板。
- 平板：辅助面板使用抽屉；手机：导航抽屉、编辑/预览切换和单列版本差异。
- 提案：基础版本到提案的真实文本差异、审核记录、必填驳回理由；过期提案不被静默接受。
- 历史：每页五条、只读查看。切换页面提示未保存内容，刷新提示丢弃；查看历史不会改变输入。
- 演示：底部固定场景工具，注明数据合成、刷新重置和未接 API。加载/无权限状态可恢复；错误不会清空编辑器。

组织管理、站点设置和账号菜单明确提示后续实施。未来页面规划为成员表格＋部门树、
站点设置表单和账号/会话安全页面；本批只交付上述四页，没有模拟真实授权、邮件或账号修改。

## 截图

以下为生产构建在 Chromium 中实际渲染的视口截图。每个页面均导出桌面、平板、手机浅深色，
共 24 张，文件名格式 `页面-尺寸-主题.png`。

| 页面 | 桌面浅色 | 桌面深色 | 手机浅色 | 手机深色 |
| --- | --- | --- | --- | --- |
| 博客首页 | [查看](screenshots/blog-desktop-light.png) | [查看](screenshots/blog-desktop-dark.png) | [查看](screenshots/blog-mobile-light.png) | [查看](screenshots/blog-mobile-dark.png) |
| 阅读 | [查看](screenshots/reading-desktop-light.png) | [查看](screenshots/reading-desktop-dark.png) | [查看](screenshots/reading-mobile-light.png) | [查看](screenshots/reading-mobile-dark.png) |
| 文章列表 | [查看](screenshots/articles-desktop-light.png) | [查看](screenshots/articles-desktop-dark.png) | [查看](screenshots/articles-mobile-light.png) | [查看](screenshots/articles-mobile-dark.png) |
| 编辑审核 | [查看](screenshots/editor-desktop-light.png) | [查看](screenshots/editor-desktop-dark.png) | [查看](screenshots/editor-mobile-light.png) | [查看](screenshots/editor-mobile-dark.png) |

平板截图位于同一目录，文件名尺寸部分为 `tablet`。Playwright 默认把最新截图写入忽略的
`test-results`；只有人工检查后导出的设计截图进入此目录，不提交测试日志、trace 或构建文件。

![博客首页](screenshots/blog-desktop-light.png)
![编辑工作台](screenshots/editor-desktop-dark.png)
