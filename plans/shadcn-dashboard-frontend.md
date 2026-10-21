# Shadcn Dashboard 前端风格重构计划

## Context｜背景

用户希望参考 https://github.com/shadcndashboard/shadcndashboard 的组件风格重构前端。本次是已完成 UI 改善后的新一轮设计调整，不重新执行上一份计划，也不回退真实业务行为。

### 首轮发现

- 上游是 React + Vite、Tailwind v4、Base UI 项目，并非本仓库的 Next App Router + Radix 实现；不能把完整模板、路由或 Provider 直接搬入。
- 上游参考版本锁定为 **`386235c3199168fa743db593d7acf014a40f1ca1`**。已核对仓库源码和官方 Demo 的 OG 图片；图片显示黑白中性色、细边框、扁平分区及嵌入式侧栏/内容框。OG 图只作风格参考，不代表已浏览验证全部 Demo 页面。
- 上游 `src/css/globals.css` 导入 `style-lyra.css`，包含 Geist 字体、语义色、阴影与圆角变量；Lyra 部分组件使用直角、较小字号/间距。本轮按已确认方向适配为舒展尺寸，不原样照搬密度。
- 上游 `FullLayout.tsx` 使用侧栏＋带细边框的 inset 内容容器；`Header.tsx` 含侧栏控制、搜索、通知和用户菜单。我们只采用布局语言：导航、主题、身份和退出必须来自真实已有能力，不添加不存在的全局搜索、通知、统计或模板版本徽章。
- 上游 `card.tsx` 已有标题/说明/操作/内容/底栏分槽；本仓库尚无 Card 组件，多业务页重复卡片结构，可新增小型纯展示 Card 并直接供这些页面使用。已有 Button/Input/Tabs/Dialog/Sheet 均可原位适配；不另建第二套模板 UI。
- 上游 Base UI 的 `data-open`/`data-closed` 和按钮行为不能直接代入 Radix；保留本仓库 `asChild`、`data-state`、受控输入、焦点和关闭保护语义，仅适配对应视觉状态。
- 本仓库已有统一明暗主题/品牌色、响应式导航、CodeMirror、真实表单和测试。字体继续使用当前系统/中文字体栈；不引入 Geist 下载、模板图片或新的依赖。
- 上游根许可证为 MIT（Copyright © 2026 Shadcn Dashboard）。如复制实质性组件/样式，保留相应版权许可；字体、图片等资产另核来源与许可，不默认照搬演示素材。
- 当前已有与本轮无关的未提交修改：`cmd/app/middleware/identity.go`、`cmd/app/middleware/identity_test.go`、`pkg/config/config_test.go`、`pkg/config/identity.go`。本轮不改动、不撤销、不代为提交这些内容。

## Approach｜建议方向

- 采用中性色表面、清晰细边框、扁平分区、弱阴影和偏直角的小圆角；借鉴参考侧栏/顶栏、Card 分槽、表单和列表组织方式，不只做换色。品牌色继续由站点配置驱动按钮/重点操作，不能为模仿黑白 Demo 擅自改写配置。
- 维持正文约 18px/舒适行高及有限行宽；管理控件使用可读字号和舒展间距，手机主要触控目标不低于既有 44px。先用文档列表与 Agent 连接面板作实际样例自检，再推进全部页面，不增加第二次范围确认或只交付样例。
- 在现有组件体系内适配，不迁移 Vite、React Router、模拟接口、图表或富文本编辑器。
- 先锁定参考提交与具体页面，并产出与现有业务的对应关系；选取代表性页面确认风格后再扩展，避免仅更换颜色或整站盲目照抄。
- 保留真实 API/权限、SSR 发布快照、Guard、本地缓冲、CAS、明确委托和引用保护。中文文案、站点品牌和明暗主题继续有效。
- 按已确认的全站覆盖与舒展密度推进；不新增业务功能、伪造统计、引入模板的演示身份或营销入口。

## Files to modify｜关键改动范围

- `web/src/app/globals.css`：全站语义色、表面层级、边框/圆角、排版和既有页面样式；不整体拷入上游 Lyra 样式表。
- `web/src/components/ui/button.tsx`、`input.tsx`、`textarea.tsx`、`badge.tsx`、`tabs.tsx`、`dialog.tsx`、`sheet.tsx`、`dropdown-menu.tsx`、`modal.tsx`：适配组件外观及各状态，保留当前调用 API 和 Radix 行为；无直接需要的文件不机械修改。
- 新增 `web/src/components/ui/card.tsx`：供现有文档筛选、管理列表/设置区域的重复 Card 结构直接使用，避免每页继续复制标题/说明/操作/底栏样式。必要时新增小型 `field.tsx`，直接用于连接、组织和站点表单的标签/说明/错误组合；不搬入整套组件目录或另建设计系统。
- `web/src/components/workspace-shell.tsx`：侧栏、顶栏、内容边框、手机导航；保留最长路径选中和 viewport 高度契约。
- `web/src/components/real/documents.tsx`、`files.tsx`：统一工具栏、筛选、列表/预览与编辑面板。
- `web/src/components/real/chat.tsx`、`tasks.tsx`：统一多栏面板、消息/输入、状态、任务列表/看板及执行详情的组件语言，不改轮询、滚动锚点或执行语义。
- `web/src/components/real/knowledge.tsx`、`agents.tsx`、`organization.tsx`、`site.tsx`：统一页签、列表、详情、设置与表单。`site-appearance.tsx`/`web/src/lib/brand.ts` 只在品牌与新主题衔接确有必要时调整。
- `web/src/components/real/auth.tsx`、`web/src/components/public-header.tsx`、`web/src/app/page.tsx`、`web/src/app/docs/[slug]/page.tsx`：登录/邀请与公开阅读同步视觉，不把 SSR 页面改为客户端取数。
- `web/tests/integration/ui-regression.flow.ts` 和直接受影响的现有 integration/组件测试：继续真实流程与视觉检查，不重建测试框架。
- 如复制实质性上游实现，新增 `web/THIRD_PARTY_NOTICES.md`，记录固定来源/文件和完整 MIT 声明；不改本仓库自身许可证，不复制无用途资产。

### 参考到本项目的映射

| 上游固定版本内的参考 | 本项目落点 | 采用/保留 |
| --- | --- | --- |
| `src/css/globals.css`、`src/css/styles/style-lyra.css` | `globals.css`、现有 UI 组件 | 采用中性表面/细边框/扁平分区；调整紧凑尺寸，品牌仍由站点配置控制 |
| `src/layouts/full/FullLayout.tsx`、`vertical/sidebar/Sidebar.tsx`、`vertical/header/Header.tsx` | `workspace-shell.tsx` | inset 式外壳与导航分组；保留真实路由、Guard、缓存清理和手机 Sheet |
| `src/components/ui/card.tsx`、`field.tsx` | 小型 Card/必要 Field 与现有表单 | 采用分槽结构，不引入 Base UI Label、第二套 Provider 或表单框架 |
| `src/components/ui/button.tsx` 等 | 已有 Button/Input/Badge/Tabs/Dialog/Sheet | 迁移视觉，不迁移 `data-open`/`render` API；保留 Radix `asChild`/`data-state` 和原生语义 |

参考文件链接均以仓库提交 `386235c3199168fa743db593d7acf014a40f1ca1` 为准，不跟随浮动分支自动更新。

## Reuse｜已有能力

- `web/src/components/providers.tsx` 的 `SafeLink`/`useGuard`、既有 Query/会话层：保持导航保护与缓存隔离。
- `web/src/components/ui/`、`web/src/lib/utils.ts` 的 `cn`：沿用既有组件 API 与变体机制。
- `web/src/components/real/site-appearance.tsx`、`web/src/lib/brand.ts`：主题与品牌前景对比度。
- `web/src/components/markdown-editor.tsx`、`merge-view.tsx`、`markdown.tsx`：保留编辑、差异与安全阅读。
- 现有 HTTPS Playwright、axe 及真实模型/字节测试夹具，不导入上游 MSW 或演示数据。

## Steps｜实施顺序

- [x] **1. 建立固定参考与真实基线。** 批准后对照固定上游源码与 Demo，记录参考组件到业务页面的映射；用现有隔离真实 Go/数据库夹具采集当前代表页面与状态截图，核对 MIT 记录和无关工作区改动。**验收：**明确采用的结构、视觉变量、必要组件与排除项；不引入模板 Mock、统计卡片、通知或营销入口，不在实施中重开已确认的范围讨论。
- [x] **2. 适配主题与基础组件。** 将中性色表面、细边框、弱阴影、小圆角及状态样式落实到既有组件；添加直接使用的 Card/必要 Field，保留品牌色、可读字号和手机触控尺寸。以真实文档列表与连接编辑面板形成完整样例并自检截图，不止改 CSS 变量。**验收：**浅/深色、hover/focus/disabled/busy/invalid 及长标签均合理；原调用、键盘和 CAS 保稿不变，实际复制的许可已保留。样例通过后继续全站，不额外等待一次产品授权。
- [x] **3. 改造全站外壳与公共页面。** 工作区采用参考 inset 外壳、分组侧栏、细边框顶栏及一致页面标题/操作区；手机沿用可访问 Sheet。同步公开头部/首页/阅读和登录/邀请的视觉。**验收：**路由选中、Guard/退出/缓存隔离、视口高度、焦点返回和主题/品牌仍有效；公开 SSR、metadata、发布快照和 404 保持，阅读行宽/表格/代码块不退化。
- [x] **4. 改造文档与附件。** 列表、搜索筛选、元信息、Card/详情、预览和管理操作统一；编辑器、差异与上传逻辑继续复用。**验收：**两会话 409 保稿/差异、提案、发布撤回、授权预览、公开替换确认、引用拒删、逐项上传结果/中止及文本缓冲按原语义可用，不用重置输入来解决布局问题。
- [x] **5. 改造群聊、任务与计划。** 在新组件语言下保持三栏/手机主区与面板；整理消息、引用、Agent 回复状态、任务看板/表单和执行详情。**验收：**历史锚点和有条件自动跟随不变；停止/重试、消息转任务/提炼、明确委托、发布确认、产物差异和显式导入保留；来源不可读时不展示缓存内容。
- [x] **6. 改造知识与管理页面。** 知识/Skill/候选/提炼、Agent/连接、成员/部门/邀请/所有权、站点配置均复用统一页签、Card、字段和侧面板；维护真实状态与信息层级。**验收：**审核/纠错/历史/反馈与固定版本可追溯；凭据只写不回显；冲突保留本地输入；角色和所有权确认不被视觉简化绕过；品牌/SEO 素材与保存反馈清楚。
- [x] **7. 全站回归与交付。** 复用真实 HTTPS 和响应式截图流程验证一致性、键盘与无障碍；修复本轮回归，审查差异和许可记录。**验收：**必要门禁通过，逐项记录已验/未验；不把有限截图或 axe 当完整认证，不混入并行后端修改，不自动 commit/push 或部署。

## Verification｜验证

- 实施前读取本机已安装的相关 Next 布局/Server-Client 边界文档；本任务 coding 的范围、架构、测试与注释约束已读取。本次规划未启动服务或运行代码测试，不能将上一轮结果算作本轮通过。
- 复用 `web/tests/integration/ui-regression.flow.ts`：公开首页、文章阅读、文档列表/编辑、群聊、任务、知识、Agent、附件、组织、站点共 11 类页面；认证/邀请按已有流程补充直接影响的检查。
- 在真实 Go/临时数据库环境比较改造前后截图：1440×1000、1280×800、390×844、360px，浅/深主题。代表性文档列表、连接面板、聊天和阅读需清楚体现参考项目的组件结构/边框/分区，而非仅颜色变化；不做违背舒展偏好的逐像素克隆。
- 键盘 Tab/Enter/Escape、Dialog/Sheet 焦点返回、长标题/代码/表格、空态/忙碌/失败、角色限制及本地输入必须验证；隐藏背景的弹层不能靠强制点击通过，不能删断言或改成演示成功。
- 每批完成先 `just api` 再 `just verify`；前端 `pnpm lint`、`pnpm typecheck`、`pnpm test`、完整 `pnpm build`（包含 standalone 打包）、`pnpm exec playwright test`，相关区域 axe 严重/关键项检查。只变视觉无需无条件重跑外部数据库/厂商或全部 Go race；若实际触及并发逻辑，另按受影响包验证。
- 使用独立端口与测试数据，只清理自建服务；复查用户并行改动，不 stash/reset、不混入提交。门禁若因无关改动失败，明确归因和报告，不借此修复范围外后端。
- 交付在本文件记录固定参考、主要页面前后证据、实际门禁结果、许可和外部未验项；不声称真实手机/所有浏览器或生产部署已验。

## 已确认

- **采纳程度：**组件与布局系统对齐，在现有 Radix/Next.js 上适配；不迁移 Base UI/Vite，不替换业务数据层。
- **覆盖范围：**全站统一，包括工作区、登录/邀请、公开首页与阅读；正文仍有独立阅读排版。
- **密度：**保留舒展、阅读优先的字号、留白与手机触控尺寸，不照搬参考项目部分组件的紧凑密度。

按上述固定参考与映射实施；不重新讨论已确认方向。此计划不包含自动提交、推送或生产部署。

## 实施记录

### 1. 固定参考与真实基线（完成）

- 本地参考仓库 HEAD 实际核对为 `386235c3199168fa743db593d7acf014a40f1ca1`。实际浏览官方 Demo `/apps/notes`、`/apps/blog/manage-blog`；截图 `/tmp/kc-shadcn-baseline/upstream-{notes,blog}.png`。在线 Demo 是浮动部署，只作交互/视觉佐证，实现仍以固定源码为准。
- 知识页采用 Notes 的“左侧导航/列表、右侧主工作区、顶部操作区、边框分栏”组织方式，详情保留本项目受保护的 Sheet；不搬彩色演示笔记或重置数据逻辑。附件库参考管理列表的分类工具栏、内容清单与独立操作面板；固定版本未找到独立 File Manager，不虚称复制对应页面。
- 本轮基线完整 build 与 8 项真实 HTTPS 流程通过（60179），45 张现状截图已复制到 `/tmp/kc-shadcn-baseline/`，含桌面/手机及明暗主题。基线是本轮实际新跑，不引用旧轮通过结果。
- 已读本机 Next 布局与 Server/Client 文档，保留服务端公开快照边界。现有四个后端修改已记录 `/tmp/kc-shadcn-preexisting.patch`，不纳入本轮；无模板 Mock/营销资产/字体/路由迁移。

### 2. 主题与基础组件（完成）

- 中性灰表面/边框、弱阴影和小圆角落实到现有主题与 Button/Input/Textarea/Badge/Dialog/Sheet；品牌色及其前景计算保持，主要控件舒展，手机 44px 保持。未引入 Field：现有原生 label/fieldset 足够，不额外抽象。
- 新 Card 分槽直接用于真实文档“目录标题—筛选—内容清单—分页”及模型连接配置；不是只有未使用组件或换色。Card 的固定来源与完整 MIT 已收录 `web/THIRD_PARTY_NOTICES.md`。
- 已查看文档目录和连接冲突面板实际截图（`desktop-light-documents.png`、`desktop-agent-connection-conflict.png`），层级/边框分区与配置保稿正常。浅/深、小屏、焦点/关闭及 CAS 继续使用真实流程验证。
- `just api`→`just verify`、lint/typecheck、82 单测、完整 build、定点 3 项真实 HTTPS（60379）通过；后端四文件 diff 与基线逐字一致。

### 3. 外壳与公共页面（完成）

- 工作区改为独立边框侧栏与 inset 内容框、细分隔顶栏和真实当前位置，活动导航有边框/中性底色；手机 Sheet、最长路径匹配、退出与 Guard 逻辑未改变。为 bounded 视口保留高度传递，不把外边距加到固定 100vh 外面。
- 公开头部、首页列表、阅读头部/标签和认证面板同步扁平小圆角边框语言，公开取数/metadata/404 仍为原 Server Components；正文字号、代码/表格滚动不改。
- `just api`→`just verify`、lint/typecheck、82 单测、完整 build、8 项真实 HTTPS（60579）通过，包含手机导航/焦点返回、脏稿拒绝离开、缓存清理及聊天高度/滚动行为。

### 4. 文档与附件（完成）

- 文档目录沿用已落地的 Card 分区，正文工具栏/编辑/预览/固定操作区统一细边框与小圆角，CodeMirror/差异/缓冲未替换。
- 附件目录实际改为分类侧栏＋主清单，主区分目录说明、上传/搜索、逐项结果、批操作与文件条目；手机使用原有类别选择器。类别按钮直接驱动已有服务端筛选，不伪造计数或存储图表；预览/管理/引用和模态框保留。
- 增加真实图片类别切换→文本条目消失→全部恢复断言；原覆盖/引用拒删/公开确认/文本编辑/小屏素材选择断言保留。
- `just api`→`just verify`、lint/typecheck、82 单测、完整 build、文档/附件 3 项真实 HTTPS（60779）通过。

### 5. 群聊、任务与计划（完成）

- 群列表选中态/消息/资料/输入分区改为中性表面与细边框，保留三栏、手机 Sheet 和所有消息 DOM/滚动钩子；未修改分页锚点、底部跟随判断、查询与执行提交。
- 任务视图导航改为轻量分隔；筛选复用 Card，任务条目用标题/执行状态、委托说明、时间/次数底栏分槽，看板仍只计当前真实页。计划与详情头部同步组件语言，不加入统计面板或样例任务。
- `just api`→`just verify`、lint/typecheck、82 单测、完整 build、群聊/执行/回复 3 项真实 HTTPS（60979）通过，包含历史锚点、条件跟随、取消重试、明确转任务/提炼、生成物显式导入与计划暂停恢复。

### 6. 知识与管理页面（完成）

- 知识采用 Notes 风格“分类导航＋主清单＋既有详情 Sheet”，桌面纵向导航、手机横向页签，不新增业务分类；正式知识/候选/Skill 用连续清单而非重复大卡片。响应式订阅只改变 Radix orientation，编辑器与查询未重复挂载；新增真实 ArrowDown/ArrowUp 和手机方向切换检查。
- Agent/连接列表及站点品牌/外观/SEO 复用 Card 标题/内容分槽；组织信息直接使用 Card，成员/部门/邀请/所有权保留原语义分区与确认，只统一边界/标题。现有字段/原生 label/fieldset 足够，不另建 Field。
- 已检查实际 `desktop-knowledge-layout.png`；结构变化为分栏/主清单，并非仅颜色。审核/历史/延后 Skill/提炼/固定版本、密钥不回显、CAS 保稿及站点素材流程仍通过。
- `just api`→`just verify`、lint/typecheck、82 单测、完整 build、8 项真实 HTTPS（61179）通过；后端四文件仍与原始 patch 完全一致。

### 7. 最终回归与交付（完成）

- 固定参考：`386235c3199168fa743db593d7acf014a40f1ca1`；只适配现有 Next/Radix 组件与业务布局，不包含 Base UI/Vite、演示身份/统计/通知、图表、字体、图片或新增依赖。Card 的实质适配和相关完整 MIT 已记录 `web/THIRD_PARTY_NOTICES.md`。
- 人工复核实际文档目录、连接冲突、知识分栏、附件目录及手机深色截图。发现手机知识页签在同一行过度压缩，改为不收缩、可横向滚动，保留全部标签；新增实际点击末端提炼页签、44px 最小宽度和相邻标签不重叠断言，未靠隐藏功能通过。
- 最终门禁：`just api`→`just verify`、`pnpm lint`、`pnpm typecheck`、11 文件/82 单测、完整 `pnpm build`（standalone）、8 项真实 HTTPS Playwright 全通过（独立端口 61379，3.5 分钟）；`git diff --check` 通过。每阶段结果已在上文记录，非沿用上一轮 UI 成绩。
- 前后证据：基线 `/tmp/kc-shadcn-baseline/`；最终 `/tmp/kc-shadcn-after/`（46 张截图），同名截图包含 `desktop-light-documents.png`、`desktop-agent-connection-conflict.png`、`desktop-light-chat.png`、`desktop-files.png`、`desktop-knowledge-layout.png` 及手机深色/面板对应图。上游 Notes/Blog 参考图在基线目录。截图是隔离真实数据的人工/自动检查证据，不是完整像素或无障碍认证。

| 检查 | 本轮结果 |
| --- | --- |
| 11 类页面；1280×800 浅色、360×800 深色；1440×1000/390×844 代表面板 | 通过实际截图、页面宽度与直接相关 axe 严重/关键项检查 |
| inset 外壳、手机导航、Escape/焦点返回、脏稿离开、退出缓存 | 真实流程通过；路由/Guard/会话逻辑未替换 |
| 文档编辑预览、双会话 409 保稿、提案、发布/撤回与公开 404 | 真实流程通过；SSR/metadata 代码边界保留 |
| 附件分类、字节/文本、引用拒删、覆盖 CAS/公开确认、站点素材 | 真实流程通过；上传中止原逻辑未改，本轮未额外模拟极慢网络/大批量压力 |
| 群消息滚动锚点/条件跟随、回复停止重试、消息明确转任务/提炼 | 真实流程通过，未改查询/滚动/提交逻辑 |
| 任务看板/创建/委托、计划暂停恢复、失败产物及显式附件导入 | 真实流程通过，未增加模板任务/统计 |
| 知识审核/纠错/延后 Skill/历史/反馈/提炼、Agent 固定版本 | 真实流程通过；新增桌面纵向/手机横向页签键盘与点击检查 |
| 连接密钥只写、CAS 保稿、手机组织部门、站点本地基线/冲突重载 | 真实流程通过；所有权/角色确认请求及后端语义未改 |
| 独立真实手机、Safari/Firefox、外部厂商、生产邀请邮件/部署 | 未验；本轮 Chromium 模拟视口、受控模型与临时本地字节不等同这些验证 |

- 四个用户既有后端修改与 `/tmp/kc-shadcn-preexisting.patch` 逐字比较一致；未 stash/reset、未修复或撤销它们。构建生成的 `web/next-env.d.ts` 差异已恢复。本轮只留下前端/直接测试、计划和许可记录；未自动 commit、push 或部署。

## 审查修复与决策记录（2026-10-21）

- 公开阅读页保留外链图片渲染，所有非站内图片补 `referrerPolicy="no-referrer"`；不限制为 `asset:` 图片，理由是作者可能引用外部说明图，追踪风险由禁用引用头缓解。该取舍经用户确认。
- identity 登录改为 `identifier`（用户名或邮箱）后，集成测试登录断言已同步为 `getByLabel("用户名或邮箱")`；`username` 自助设置（保留字黑名单、CAS、审计、全局唯一冲突）由 identity 工作线交付，前端 `User` 类型同步回显 `username`。
- `getByLabel("邮箱", { exact: true })` 的历史断言与本计划 §7 记录的门禁状态不一致（登录标签随后续 identity 接入变更）；本记录为最新事实，后续门禁以新断言重跑结果为准。
