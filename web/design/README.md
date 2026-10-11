# 界面设计稿与设计规范

## 本轮交互调整

- 目录树保留文件浏览器布局：默认展开普通资源根目录、折叠沙箱；侧栏可收起，桌面拖动分隔线
  调整宽度，键盘方向键／Home／End 提供等效操作。拖动目标反馈可放置／禁止，关闭节点悬停展开。
- “组织群聊”使用群列表、消息流和可收起资料栏。消息支持回复、媒体、固定版本引用与转任务；
  群资料展示成员、公告、任务及沉淀记录。移动端通过按钮展开辅助区域，不依赖拖拽。
- “知识记忆”使用领域／知识／Skill／待处理页签；领域侧栏管理别名、维护者和更新策略。
  知识与 Skill 详情提供版本、来源、差异、纠正及恢复入口；候选解释匹配依据和阻塞原因。
- 内部知识生效与公开文档发布保持独立，自动处理按钮明确标记模拟；来源不可访问时不展示内容。

2026-10-11 浏览器反馈调整：左侧目录树显示文件并支持拖动和多选，右侧内容取消拖拽。
点击目录区域展开左侧并收起右侧；点击详情区域恢复右侧，同时保留手动分隔线、键盘及手机入口。
群列表随消息栏拉长；输入区以链接识别与媒体拖放替代引用／上传按钮。群媒体归属稳定群目录，
站点引用固定版本，外链只预览域名及地址，真实网页标题抓取尚未接入。

| 新视图 | 桌面浅色 | 手机深色 |
| --- | --- | --- |
| 知识记忆 | [查看](screenshots/memory-desktop-light.png) | [查看](screenshots/memory-mobile-dark.png) |
| 知识版本详情 | [查看](screenshots/memory-knowledge-desktop-light.png) | [查看](screenshots/memory-knowledge-mobile-dark.png) |

2026-10-11 交付：Next.js / React 可交互设计稿，十一个关键页面，蓝色＋中性灰，浅深色同时实现。
工作台采用协作工具的明确分区，公开知识库突出阅读；新增模块明确标注演示，未接入模型、服务端文件或业务 API。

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

- 知识库：64px 导航、站点介绍、精选阅读、分类、关键词检索和每页八篇的文档索引。
- 阅读：公开快照、分类标签、正文与代码复制；宽屏右侧目录，内容与编辑预览共用安全渲染。
- 文档索引：224px 侧栏、56px 顶栏、状态筛选、搜索、分类及分页；版本和状态来自演示数据。
- 编辑：标题和独立保存/发布操作；正文编辑、预览、桌面分屏；属性/提案/历史放入右侧 288px 面板。
- 平板：辅助面板使用抽屉；手机：导航抽屉、编辑/预览切换和单列版本差异。
- 提案：基础版本到提案的真实文本差异、审核记录、必填驳回理由；过期提案不被静默接受。
- 历史：每页五条、只读查看。切换页面提示未保存内容，刷新提示丢弃；查看历史不会改变输入。
- 演示：底部固定场景工具，注明数据合成、刷新重置和未接 API。加载/无权限状态可恢复；错误不会清空编辑器。

- 组织群聊：多人、多 Agent 群聊，选择提及对象分别生成模拟回复；每个任务显式指定一个 Agent。
  桌面为群列表／消息／资料三列，平板两列，手机通过按钮展开会话及上下文，消息区可用键盘滚动。
- 任务：列表、状态看板、定时计划三个页签；执行记录放在详情，可查看工作副本与修改差异。重试保持任务身份，新增执行记录；执行成功与审核分开。
  一次性／每天／每周计划明确显示 Asia/Shanghai，下次时间与触发历史；暂停、启用、编辑、删除及显式模拟触发可评审。
  创建时固定基础版本，取消或停用后不产生后续结果，不自动发布，也不自动唤醒其他 Agent。
- Agent：配置职责、内置及组织 Skill、提示词、演示模型、工具／文档／附件范围及合成沙箱，创建后同步成为组织成员；组织停用状态同步。
- 文件：目录树、面包屑与当前目录内容，类型为辅助筛选；默认图片、文档附件、其他目录。普通目录支持嵌套、改名、移动和全量预检递归删除。
  本地添加模拟进度，可取消或重试；UTF-8 文本附件可编辑保存新版本。PDF / Office 不解析，压缩包不解压；固定引用保护历史和发布内容。
- 沙箱：每个 Agent 每次执行独立目录；运行中只读，默认成功／取消清理，异常暂留，持久策略保留。手动清理不会删除执行结果，任务详情与目录双向链接。
- 组织：成员、部门与邀请页签，筛选、权限、主部门和邀请状态可交互；所有者受保护，管理员限制明确。
- 站点：基础、品牌、SEO 分组和预览卡片，保存后知识库同步；品牌素材来自公开图片库，手动主题优先。
- 演示工具：身份与场景切换位于底部；所有状态仅供设计评审，刷新重置，账号安全仍作为后续入口。

资源边界、演示限额与数据流详见 [前端说明](../README.md)。新增品牌和 SEO 字段属于设计稿类型，未改变 Go DTO。

## 截图

以下为生产构建在 Chromium 中实际渲染的视口截图。每个页面均导出桌面、平板、手机浅深色，
共 90 张，文件名格式 `页面-尺寸-主题.png`。

| 页面 | 桌面浅色 | 桌面深色 | 手机浅色 | 手机深色 |
| --- | --- | --- | --- | --- |
| 知识库首页 | [查看](screenshots/blog-desktop-light.png) | [查看](screenshots/blog-desktop-dark.png) | [查看](screenshots/blog-mobile-light.png) | [查看](screenshots/blog-mobile-dark.png) |
| 阅读 | [查看](screenshots/reading-desktop-light.png) | [查看](screenshots/reading-desktop-dark.png) | [查看](screenshots/reading-mobile-light.png) | [查看](screenshots/reading-mobile-dark.png) |
| 文档列表 | [查看](screenshots/documents-desktop-light.png) | [查看](screenshots/documents-desktop-dark.png) | [查看](screenshots/documents-mobile-light.png) | [查看](screenshots/documents-mobile-dark.png) |
| 编辑审核 | [查看](screenshots/editor-desktop-light.png) | [查看](screenshots/editor-desktop-dark.png) | [查看](screenshots/editor-mobile-light.png) | [查看](screenshots/editor-mobile-dark.png) |
| 组织群聊 | [查看](screenshots/ai-desktop-light.png) | [查看](screenshots/ai-desktop-dark.png) | [查看](screenshots/ai-mobile-light.png) | [查看](screenshots/ai-mobile-dark.png) |
| 任务管理 | [查看](screenshots/tasks-desktop-light.png) | [查看](screenshots/tasks-desktop-dark.png) | [查看](screenshots/tasks-mobile-light.png) | [查看](screenshots/tasks-mobile-dark.png) |
| 状态看板 | [查看](screenshots/task-board-desktop-light.png) | [查看](screenshots/task-board-desktop-dark.png) | [查看](screenshots/task-board-mobile-light.png) | [查看](screenshots/task-board-mobile-dark.png) |
| 定时计划 | [查看](screenshots/task-schedules-desktop-light.png) | [查看](screenshots/task-schedules-desktop-dark.png) | [查看](screenshots/task-schedules-mobile-light.png) | [查看](screenshots/task-schedules-mobile-dark.png) |
| Agent 管理 | [查看](screenshots/agents-desktop-light.png) | [查看](screenshots/agents-desktop-dark.png) | [查看](screenshots/agents-mobile-light.png) | [查看](screenshots/agents-mobile-dark.png) |
| 文件管理 | [查看](screenshots/files-desktop-light.png) | [查看](screenshots/files-desktop-dark.png) | [查看](screenshots/files-mobile-light.png) | [查看](screenshots/files-mobile-dark.png) |
| Agent 执行目录 | [查看](screenshots/sandbox-desktop-light.png) | [查看](screenshots/sandbox-desktop-dark.png) | [查看](screenshots/sandbox-mobile-light.png) | [查看](screenshots/sandbox-mobile-dark.png) |
| 组织管理 | [查看](screenshots/organization-desktop-light.png) | [查看](screenshots/organization-desktop-dark.png) | [查看](screenshots/organization-mobile-light.png) | [查看](screenshots/organization-mobile-dark.png) |
| 站点设置 | [查看](screenshots/site-settings-desktop-light.png) | [查看](screenshots/site-settings-desktop-dark.png) | [查看](screenshots/site-settings-mobile-light.png) | [查看](screenshots/site-settings-mobile-dark.png) |

平板截图位于同一目录，文件名尺寸部分为 `tablet`。Playwright 默认把最新截图写入忽略的
`test-results`；只有人工检查后导出的设计截图进入此目录，不提交测试日志、trace 或构建文件。

![知识库首页](screenshots/blog-desktop-light.png)
![编辑工作台](screenshots/editor-desktop-dark.png)
![组织群聊](screenshots/ai-desktop-light.png)
![文件管理](screenshots/files-desktop-light.png)

## 验收记录

类型检查、ESLint、生产构建及依赖审计通过；61 个单元／组件用例，139 个浏览器用例，无跳过。
浏览器覆盖十一页、任务页三个视图及沙箱目录的 90 个尺寸／主题组合及 49 个交互场景，正常页面 WCAG AA 扫描无违规，无横向溢出。
保留此前文档保存、审核、发布及请求竞态覆盖，新增组织权限、文件引用、Agent 状态、任务取消和站点联动覆盖。
根目录按顺序执行 `make api`、`make verify`；没有修改业务 API 或数据库结构。
PostgreSQL／Redis 条件集成测试未配置，本轮不将其报告为已执行；这些新增页面仍为前端原型。
