# 工作台浏览器验收

仅在隔离临时 SQLite 部署中执行，脚本会创建文章、提案及历史数据。
Node/npm 与 Playwright CLI 是测试工具，不是应用默认启动依赖。
先用本机 `init` 建立测试所有者，启动应用并通过浏览器登录 `/workspace`。
本机使用 `http://localhost`，保持 Secure Cookie；不要降低生产 Cookie 安全配置。

```powershell
npx.cmd --yes --package @playwright/cli playwright-cli -s=kc-workspace open http://localhost:8081/workspace
# 按 snapshot 中的元素引用完成登录，再执行：
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/ui/check.ps1 -Check publishing
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/ui/check.ps1 -Check workspace
```

publishing 验证浏览器创作、提案接受、稳定发布快照、撤回及历史/提案分页。
workspace 使用受控延迟及故障响应验证保存期间输入保留、逆序读取、驳回、差异、
不可执行文本、保存失败及取消切换保护。它结束时保留未保存输入；再次运行前先保存，
或手动确认放弃并刷新。检查必须返回 `passed: true`，弹窗产生的提前输出不代表通过。

脚本经 CLI `--filename` 执行，避免 Windows 参数转义与批处理长度问题。
浏览器记录目录、临时数据库、二进制及截图不加入 Git 提交，完成后清理测试部署。
