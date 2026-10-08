# Knowledge-Core 前端设计预览

四个可交互页面：公开博客 `/`、阅读 `/posts/knowledge-in-motion`、文章列表
`/workspace/articles`、编辑与审核 `/workspace/articles/30000000-0000-4000-8000-000000000001`。
新建入口为 `/workspace/articles/new`。当前没有真实登录、业务 API、数据库或上传功能。

## 运行与交付

Node.js 24 LTS，pnpm 10.22；直接依赖固定版本，提交 `pnpm-lock.yaml`。

```powershell
cd web
pnpm install --frozen-lockfile
pnpm dev
```

浏览 `http://localhost:3000`，底部标明“设计预览”。场景选择支持正常、空列表、加载中、
无权限、版本冲突和请求失败；冲突/失败在编辑页可用于模拟写入错误。
主题支持系统、浅色和深色，保存主题偏好；文章内容仅存在于浏览器内存，刷新会重置。

```powershell
pnpm build
$env:HOSTNAME = '127.0.0.1'
$env:PORT = '3000'
pnpm start
```

构建采用 Next.js standalone，脚本把 `.next/static` 复制到独立服务目录。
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

内部链接、刷新及现代浏览器的前进/后退提供未保存保护；历史切换使用 Navigation API。
本批浏览器验收为当前 Chromium，旧浏览器的历史导航能力不在本批支持范围。

后续真实接口经 Next.js 同源转发到 Go `/api/v1`，保持 Cookie、CSRF、响应信封和错误语义；
前端不拥有业务权限判断。公开页届时从 Go 动态读取已发布版本，再完成 SEO 元数据、canonical 和
发布/撤回即时可见的验收。私有请求不进入共享缓存，写操作不自动重试。
内容接入通过后逐项实施组织管理、账号安全及站点设置，再移除 Go 内嵌页面；本批未执行切换。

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
Playwright 覆盖 1440/1024/390 宽度与浅深色共 24 个页面组合，并运行 13 个交互场景。
包括 axe WCAG AA 扫描、滚动焦点、移动端导航/差异、无横向溢出、代码复制、请求竞态、审核及发布闭环。
Vitest / Testing Library 验证状态原子性、输入边界和 Markdown 安全。

本批结果：10 个单元/组件用例、37 个浏览器用例、生产构建、lint 和类型检查全部通过，
生产依赖审计未发现已知漏洞。根目录先执行 `make api` 再执行 `make verify`，Go 默认检查通过；
PostgreSQL / Redis 条件测试本批未启用，后端代码未改动，不把跳过描述为本轮验证。

截图和视觉规范见 [设计交付](design/README.md)。测试运行目录不提交，仅导出设计截图。
ESLint 10 使用兼容的 TypeScript、React Hooks 和官方 Next.js 规则插件，不依赖旧的预置配置。
UI 基础组件的来源和 MIT 声明保留在 `SHADCN-LICENSE.md`，本地修改包含配色、对比度和中文关闭标签。
