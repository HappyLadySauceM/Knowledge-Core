# 博客前端

启动方式和 HTTPS 配置见 [项目说明](../README.md)。在本目录执行以下检查。

```bash
pnpm lint
pnpm typecheck
pnpm test
pnpm exec playwright install chromium
pnpm test:e2e
pnpm audit --prod --registry=https://registry.npmjs.org
```

浏览器测试启动独立 Go 进程、临时 SQLite、临时媒体目录和本地 HTTPS 入口。需要 Go、OpenSSL 和 Chromium 运行库。测试结束后自动移除临时数据。生产构建使用 `pnpm build`，启动使用 `pnpm start`。
