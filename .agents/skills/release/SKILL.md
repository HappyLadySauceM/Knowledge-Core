---
name: release
description: 为 Knowledge-Core 准备正式版 PR、撰写 GitHub Release 升级说明、手动发行并核验产物。适用于版本规划、发布说明和正式发行请求，日常候选版由工作流管理。
---

# Knowledge-Core 正式发行

按用户要求选择阶段。只要求草拟说明或准备 PR 时，到该阶段为止。触发正式发行前确认用户已明确要求发布。

## 确定范围

- 按 [git 技能](../git/SKILL.md) 隔离工作树，执行 `git fetch origin main --tags`。用 `gh release view --json tagName,body` 获取上个正式版及其说明，排除草稿和候选版。
- 查看 `git log <上版>..origin/main`、对应 PR 和文件差异，重点核对公开接口、数据库迁移、配置默认值与旧部署覆盖。按[版本规则](../../../docs/versioning.md)确定版本，检查远端标签和草稿是否冲突。
- 同步 `pkg/version/VERSION`、README 的 KC_TAG 和版本文档中的当前版本。保留历史说明和测试样例。

## 撰写 docs/releases/vX.Y.Z.md

对照上个正式版核对升级路径，沿用下列章节结构。工作流自动添加下载表和镜像地址。正文也会进入签名清单并在后台显示。

- 「⚠️ 升级前必读」写清谁受影响、升级前后需要做什么。按实际情况说明备份、迁移、回退限制、旧配置处理。区分从上版升级与首次安装，用目标标签的绝对链接指向对应指南。
- 「更新亮点」先概括用户能做什么，再按新增功能、问题修复、工程改进分组。每项链接对应 PR，删除空分组和上版专属警告。
- 核实贡献者并致谢。scripts/build/release.mjs 自动追加完整变更链接，正文无需重复。

### 写作示例

- [Knowledge-Core v2.4.0](../../../docs/releases/v2.4.0.md) 是本站中文正文的结构示例。即使上一版临时调整了标题，也沿用「⚠️ 升级前必读」「更新亮点」和贡献者致谢。
- [DS-Bot Releases](https://github.com/Fei-Craft/DS-Bot/releases) 可参考[正式版 v0.4.15](https://github.com/Fei-Craft/DS-Bot/releases/tag/v0.4.15) 的亮点概述、分组和逐条 PR 链接。性能改动较多时，可在「更新亮点」下单列「⚡ 体验与性能优化」。本站只写中文正文，下载表、镜像地址和完整变更链接交给工作流生成。

## 发行与核验

1. 按仓库要求验证、提 PR。合并后重新获取 main，核对新增提交是否影响版本或说明，记录目标 SHA。
2. 已获发行授权时，在 main 执行 `gh workflow run build-images.yml --ref main -f version=vX.Y.Z -f skip_verify=false`。由工作流创建标签。用事件、时间和 headSha 定位本次 workflow_dispatch，跟踪到 release 作业成功。
3. 核对远端标签指向目标 SHA、GitHub Latest 为该正式版、正文正确、1Panel 包、Linux amd64 包、manifest.json、manifest.sig 和 release.pub 齐全。核对清单版本与提交、签名及 GHCR 版本和 latest 摘要。返回 PR、发行页和运行链接。
4. 中断或失败时先查原运行、草稿、标签与镜像状态，按版本文档的失败重试流程恢复。避免重复触发或移动已发布标签。
