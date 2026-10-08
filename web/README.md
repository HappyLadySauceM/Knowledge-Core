# Knowledge-Core 前端设计预览

十个可交互页面：公开博客 `/`、阅读 `/posts/knowledge-in-motion`、文章列表
`/workspace/articles`、编辑与审核 `/workspace/articles/30000000-0000-4000-8000-000000000001`。
新建入口为 `/workspace/articles/new`。新增协作会话 `/workspace/ai`、任务 `/workspace/ai/tasks`、
Agent `/workspace/ai/agents`、文件 `/workspace/files`、组织 `/workspace/organization`、
站点设置 `/workspace/settings/site`。当前没有真实登录、业务 API、数据库、模型调用或服务端上传。

## 运行与交付

Node.js 24 LTS，pnpm 10.22；直接依赖固定版本，提交 `pnpm-lock.yaml`。

```powershell
cd web
pnpm install --frozen-lockfile
pnpm dev
```

浏览 `http://localhost:3000`，底部标明“设计预览”。场景选择支持正常、空列表、加载中、
无权限、版本冲突和请求失败；冲突/失败在编辑页可用于模拟写入错误。
主题支持系统、浅色和深色，保存主题偏好；内容和本地文件仅存在于浏览器内存，刷新会重置。
演示身份可切换所有者、管理员和成员；这些前端检查仅供评审，不构成真实服务端授权。

```powershell
pnpm build
$env:HOSTNAME = '127.0.0.1'
$env:PORT = '3000'
pnpm start
```

构建采用 Next.js standalone，脚本把 `.next/static` 和 `public` 复制到独立服务目录。
可将 `.next/standalone` 整个目录交付到 Node.js 24 环境并运行 `node server.js`。
所有页面包含 noindex 元数据，所有响应包含 `X-Robots-Tag: noindex, nofollow, noarchive`。
演示页面不是可收录的生产博客；未知或未发布演示文章显示不可用状态，HTTP 404 与真实发布数据
的服务端判断将在真实 API 接入时实现。

## 实现边界

- `src/app` 负责 Next.js 页面，`src/components` 负责布局和交互，UI 基础组件来自 shadcn/ui 并本地定制。
- `src/lib/demo` 保存与现有文章/提案 DTO 对应的合成数据和显式操作，不提供网络端口或通用业务服务。
- 每个浏览器 Provider 拥有独立 Store；静态 SSR 初始数据稳定，不存在服务端全局可写共享状态。
- 发布读取独立快照；接受提案新增草稿，驳回不改文章；历史与发布版本一致，历史查看只读。
- React Hook Form / Zod 管理输入；编辑缓冲独立于已保存版本，写请求期间允许继续输入，迟到响应不替换新增输入。
- 读取支持取消；路由切换时取消旧读取。内存写入串行，不自动重试；失败不提交部分状态。
- CodeMirror 6 和 Merge 按需加载；阅读/预览使用同一 react-markdown + remark-gfm 组件，丢弃 HTML 与危险 URL。
- TanStack Query 在真实接口接入时引入，本批没有为演示数据安装未使用的请求缓存层。

## 新增模块与联动

- 组织：成员、人类／Agent 筛选、部门树、主部门分配、邀请创建／撤销／模拟接受。
  所有者受保护，管理员只管理普通成员；Agent 管理与成员停用共用身份状态。
- AI：多人、多 Agent 会话，显式提及分别回复，普通消息不触发机器人；回复不递归唤醒。
  会话输入按会话保留。任务每次指定一个 Agent，最多两个模拟执行同时运行，队列总计最多 20 项。
  取消不产生结果；重试建立新的执行。结果生成草稿或提案，不自动发布，提案保留分派时的基础版本。
- Agent：职责、提示词与工具／文章／文件范围分开配置，模型只有两个合成连接，不接收真实密钥。
- 文件：按图片／文档／压缩包／其他筛选，文件夹独立管理，支持本地选择、拖放、移动和批量删除。
  每批最多 30 个，单文件 20 MiB，总计 100 MiB；均为演示限制。图片签名检查通过后才创建预览 URL，
  文档和压缩包只展示元数据，不解析或解压；SVG／HTML 不作为活动内容打开。
  默认私有，公开需明确操作，链接为 `.invalid` 示例。草稿、发布、历史、提案、站点、会话及任务引用阻止删除。
  添加取消、删除和 Provider 销毁释放对象 URL；上传代次检查防止旧读取覆盖重试。
- 文章：素材选择插入 `asset:<id>` 演示引用，Markdown 只从当前 Store 安全解析；公开阅读只显示公开素材，
  发布阻止私有／不可用引用；已保存且无未保存修改的文章可显式分派 Agent 任务。
- 站点：基础信息、公开 Logo、品牌色、默认主题和搜索／分享示意。保存才影响博客，失败保留缓冲；
  新访客使用站点默认主题，已有手动主题偏好优先。品牌按钮前景与链接颜色按对比度推导。
  品牌及 SEO 属于新增演示类型，不代表 Go DTO 已支持这些字段，设计页依然禁止收录。

栅格预览的释放遵循 [对象 URL 生命周期](https://developer.mozilla.org/en-US/docs/Web/API/URL/revokeObjectURL_static)。
Markdown 保留 [react-markdown 安全默认值](https://github.com/remarkjs/react-markdown#security)，
新增 `asset:` 仅用于 ID 查找，从不作为浏览器导航地址执行。

内部链接、刷新及现代浏览器的前进/后退提供未保存保护；历史切换使用 Navigation API。
本批浏览器验收为当前 Chromium，旧浏览器的历史导航能力不在本批支持范围。

后续真实接口经 Next.js 同源转发到 Go `/api/v1`，保持 Cookie、CSRF、响应信封和错误语义；
前端不拥有业务权限判断。公开页届时从 Go 动态读取已发布版本，再完成 SEO 元数据、canonical 和
发布/撤回即时可见的验收。私有请求不进入共享缓存，写操作不自动重试。
内容接入通过后逐项接入组织和站点接口，账号安全与新增后端模块单独实施，再移除 Go 内嵌页面；本批未执行切换。

## 检查

```powershell
pnpm lint
pnpm typecheck
pnpm test
pnpm build
pnpm exec playwright install chromium
pnpm test:e2e
pnpm audit --prod
```

E2E 自动启动生产 standalone 服务，固定测试端口 45468，运行结束关闭；端口需空闲。
Playwright 覆盖 1440/1024/390 宽度与浅深色共 60 个页面组合，并运行 25 个交互场景。
包括 axe WCAG AA 扫描、滚动焦点、移动端导航/差异、无横向溢出、代码复制、请求竞态、审核及发布闭环。
Vitest / Testing Library 验证状态原子性、输入边界和 Markdown 安全。

新增模块的最终结果见设计交付；验收包含 27 个单元/组件用例、85 个浏览器用例、生产构建、lint 和类型检查。
此前四页基线为 10 个单元/组件用例、37 个浏览器用例，全部有效覆盖保留。
生产依赖审计及仓库检查在最终交付时记录实际结果；
根目录先执行 `make api` 再执行 `make verify`；
PostgreSQL / Redis 条件测试本批未启用，后端代码未改动，不把跳过描述为本轮验证。

截图和视觉规范见 [设计交付](design/README.md)。测试运行目录不提交，仅导出设计截图。
ESLint 10 使用兼容的 TypeScript、React Hooks 和官方 Next.js 规则插件，不依赖旧的预置配置。
UI 基础组件的来源和 MIT 声明保留在 `SHADCN-LICENSE.md`，本地修改包含配色、对比度和中文关闭标签。
